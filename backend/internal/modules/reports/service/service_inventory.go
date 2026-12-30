package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const productLookupChunk = 500

// lookupMaxRows bounds lookup pagination loops so a huge catalog or misbehaving
// backend cannot spin indefinitely or exhaust memory.
var lookupMaxRows = 100_000

// GetInventoryValuation joins stock levels with products to calculate total value.
func (s *DefaultReportService) GetInventoryValuation(
	ctx context.Context,
	req types.ReportRequest,
) (*types.InventoryValuationResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetInventoryValuation")
	defer span.End()
	ctx = logging.WithOperation(ctx, "reports", "GetInventoryValuation")
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	if s.authz != nil && !plugincaps.SeesProductCost(ctx, s.authz) {
		return nil, plugincaps.ErrProductCostHidden
	}
	resolved, err := resolveReportScope(ctx, req)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.inventory.scope_resolve_failed",
			fmt.Errorf("resolve report scope: %w", err),
		)
	}
	// One company's stock at its own costs: without a company the rows of
	// every company (in their own currencies and costing methods) would add
	// up to one meaningless total.
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("choose a company to value its inventory")
	}

	stockFilters := map[string]any{"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID}

	levels, err := s.listStockLevelsForValuation(ctx, stockFilters)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.inventory.list_stock_levels_failed",
			fmt.Errorf("list stock levels: %w", err),
		)
	}

	// Unit cost under the inventory module's costing method (the one COGS is
	// posted with); the product cost_price is the fallback for products the
	// engine cannot value.
	engineCosts, method, err := s.inventoryEngineUnitCosts(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.inventory.engine_valuation_failed",
			fmt.Errorf("value inventory: %w", err),
		)
	}

	decimals := money.Decimals("")
	if s.repo != nil {
		if decimals, err = s.companyDecimals(ctx, resolved.CompanyID); err != nil {
			return nil, err
		}
	}

	// Warehouse names: one product's stock in two warehouses is two rows.
	warehouseNames := map[string]string{}
	warehouses, err := listLookupPages(ctx, func(ctx context.Context, limit, offset int32) ([]map[string]any, error) {
		rows, _, err := s.inventory.ListWarehouses(ctx, stockFilters, limit, offset)
		return rows, err
	})
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.inventory.list_warehouses_failed",
			fmt.Errorf("list warehouses: %w", err),
		)
	}
	for _, w := range warehouses {
		warehouseNames[crud.Stringify(w["id"])] = crud.Stringify(w["name"])
	}

	rows := make([]types.InventoryValuationRow, 0, len(levels))
	var grandTotal float64
	productIDs := make(map[string]struct{})
	for _, sl := range levels {
		productID := crud.Stringify(sl["product_id"])
		if productID == "" {
			continue
		}
		productIDs[productID] = struct{}{}
	}

	productsByID := map[string]map[string]any{}
	if len(productIDs) > 0 {
		neededIDsList := make([]any, 0, len(productIDs))
		for id := range productIDs {
			neededIDsList = append(neededIDsList, id)
		}
		// The repository caps an $in list at 500 values.
		for start := 0; start < len(neededIDsList); start += productLookupChunk {
			end := min(start+productLookupChunk, len(neededIDsList))
			// Stock can outlive its product: a deleted or archived one still needs its name and cost.
			productFilters := map[string]any{
				"tenant_id":        resolved.TenantID,
				"company_id":       resolved.CompanyID,
				"id":               map[string]any{"$in": neededIDsList[start:end]},
				"include_deleted":  true,
				"include_archived": true,
				"__fields":         []string{"id", "name", "full_name", "cost_price", "deleted_at"},
			}
			products, err := s.listProductsForValuation(ctx, productFilters)
			if err != nil {
				return nil, logging.LogAndReturn(
					ctx,
					"reports.inventory.list_products_failed",
					fmt.Errorf("list products: %w", err),
				)
			}
			for _, p := range products {
				id := crud.Stringify(p["id"])
				if id == "" {
					continue
				}
				if _, needed := productIDs[id]; needed {
					productsByID[id] = p
				}
			}
		}
	}

	variantsByID, err := s.variantsForValuation(ctx, resolved.TenantID, resolved.CompanyID, levels)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.inventory.list_variants_failed",
			fmt.Errorf("list variants: %w", err),
		)
	}

	var negativeRows, unknownCostRows int
	for _, sl := range levels {
		productID := crud.Stringify(sl["product_id"])
		if productID == "" {
			continue
		}

		qty := productfields.StockQuantity(sl)
		product, productFound := productsByID[productID]
		variant := variantsByID[crud.Stringify(sl["product_variant_id"])]
		unitCost, costKnown := valuationUnitCost(engineCosts[productID], product, productFound, variant)
		costUnknown := !costKnown
		if costUnknown {
			unknownCostRows++
		}

		// Negative on-hand is flagged and valued (negatively) at its cost, as
		// the ledger holds it: the sale below zero already took that cost out
		// of the inventory account, and the receipt that covers it puts it
		// back. Valued at zero, the report would not agree with the ledger.
		negative := qty < 0
		if negative {
			negativeRows++
		}
		value := money.Round(qty*unitCost, decimals)
		grandTotal = money.Round(grandTotal+value, decimals)
		productName := crud.Stringify(sl["product_name"])
		if name := crud.Stringify(variant["name"]); name != "" {
			productName = name
		} else if productName == "" {
			productName = valuationProductName(product)
		}
		warehouseID := crud.Stringify(sl["warehouse_id"])
		rows = append(rows, types.InventoryValuationRow{
			ProductID:      productID,
			ProductName:    productName,
			WarehouseID:    warehouseID,
			WarehouseName:  warehouseNames[warehouseID],
			Quantity:       qty,
			UnitCost:       unitCost,
			TotalValue:     value,
			NegativeStock:  negative,
			CostUnknown:    costUnknown,
			ProductDeleted: productFound && crud.Stringify(product["deleted_at"]) != "",
		})
	}
	if negativeRows > 0 || unknownCostRows > 0 {
		logging.InfraEvent(ctx, slog.LevelWarn, "reports.inventory.valuation_gaps",
			slog.Int("negative_stock_rows", negativeRows),
			slog.Int("unknown_cost_rows", unknownCostRows),
		)
	}

	resp := &types.InventoryValuationResponse{
		Rows:              rows,
		TotalValue:        money.Round(grandTotal, decimals),
		NegativeStockRows: negativeRows,
		UnknownCostRows:   unknownCostRows,
		ValuationMethod:   method,
	}
	return resp, nil
}

// A recorded zero is a free item. Only an absent variant cost inherits the
// product cost, as in the inventory engine's averageCosts.unitCost.
func valuationUnitCost(engineCost float64, product map[string]any, productFound bool, variant map[string]any) (cost float64, known bool) {
	if c, present := conv.AsFloat64(variant["cost_price"]); present && c >= 0 {
		return c, true
	}
	if engineCost != 0 {
		return engineCost, true
	}
	if productFound {
		if c, present := conv.AsFloat64(product["cost_price"]); present && c >= 0 {
			return c, true
		}
	}
	return 0, false
}

// variantsForValuation loads the variants the stock rows hold, by id.
func (s *DefaultReportService) variantsForValuation(ctx context.Context, tenantID, companyID string, levels []map[string]any) (map[string]map[string]any, error) {
	seen := map[string]struct{}{}
	var ids []any
	for _, sl := range levels {
		if id := crud.Stringify(sl["product_variant_id"]); id != "" {
			if _, dup := seen[id]; !dup {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	out := make(map[string]map[string]any, len(ids))
	for start := 0; start < len(ids); start += productLookupChunk {
		end := min(start+productLookupChunk, len(ids))
		// As for products: stock can outlive its variant or the variant's product.
		filters := map[string]any{
			"tenant_id": tenantID, "id": map[string]any{"$in": ids[start:end]},
			"include_deleted": true, "include_archived_products": true,
			"__fields": []string{"id", "name", "cost_price"},
		}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		rows, err := listLookupPages(ctx, func(ctx context.Context, limit, offset int32) ([]map[string]any, error) {
			rows, _, err := s.catalogLookup.ListVariantRecords(ctx, filters, limit, offset)
			return rows, err
		})
		if err != nil {
			return nil, err
		}
		for _, v := range rows {
			out[crud.Stringify(v["id"])] = v
		}
	}
	return out, nil
}

func valuationProductName(product map[string]any) string {
	if name := crud.Stringify(product["name"]); name != "" {
		return name
	}
	return crud.Stringify(product["full_name"])
}

// inventoryEngineUnitCosts supplies an engine override only for methods whose
// costs differ from the recorded moving average on each product and variant.
func (s *DefaultReportService) inventoryEngineUnitCosts(
	ctx context.Context,
	tenantID, companyID string,
) (map[string]float64, string, error) {
	const fallbackMethod = "product_cost"
	if companyID == "" {
		return nil, fallbackMethod, nil
	}
	valuation, err := s.inventory.ValueInventory(ctx, tenantID, companyID)
	if err != nil {
		return nil, "", err
	}
	if valuation == nil {
		return nil, fallbackMethod, nil
	}
	if valuation.Truncated {
		logging.InfraEvent(ctx, slog.LevelWarn, "reports.inventory.engine_valuation_truncated",
			slog.String("company_id", companyID),
		)
		return nil, fallbackMethod, nil
	}
	// The weighted-average aggregate includes goods in transit at their dispatch
	// costs and may mix variants. Its rounded total divided by total quantity
	// is not a warehouse row's stored unit cost.
	if valuation.Method == "weighted_average" {
		return nil, valuation.Method, nil
	}
	costs := make(map[string]float64, len(valuation.Items))
	for _, item := range valuation.Items {
		if item.Quantity > 0 && item.Value > 0 {
			costs[item.ProductID] = item.Value / item.Quantity
		}
	}
	return costs, valuation.Method, nil
}

func (s *DefaultReportService) listStockLevelsForValuation(
	ctx context.Context,
	filters map[string]any,
) ([]map[string]any, error) {
	inventory := s.inventory
	return listLookupPages(ctx, func(ctx context.Context, limit, offset int32) ([]map[string]any, error) {
		rows, _, err := inventory.ListStockLevels(ctx, filters, limit, offset)
		return rows, err
	})
}

func (s *DefaultReportService) listProductsForValuation(
	ctx context.Context,
	filters map[string]any,
) ([]map[string]any, error) {
	return listLookupPages(ctx, func(ctx context.Context, limit, offset int32) ([]map[string]any, error) {
		rows, _, err := s.catalogLookup.ListProductRecords(ctx, filters, limit, offset)
		return rows, err
	})
}

func listLookupPages(ctx context.Context, fetch func(ctx context.Context, limit, offset int32) ([]map[string]any, error)) ([]map[string]any, error) {
	ctx = pagination.WithScan(ctx)
	batch := pagination.ScanPageSize
	var all []map[string]any
	var offset int32
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, err := fetch(ctx, batch, offset)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < int(batch) {
			break
		}
		if lookupMaxRows > 0 && len(all) >= lookupMaxRows {
			return nil, fmt.Errorf("inventory valuation lookup exceeded safety row limit (%d)", lookupMaxRows)
		}
		offset += batch
	}
	return all, nil
}
