package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// valuationMethodWeightedAverage is the one costing method: receipts blend
// their cost into the moving average (cost_price), landed costs are
// capitalised into it, and every issue, sale, write-off and count variance is
// relieved at it. The inventory accounts carry exactly on-hand x average.
const valuationMethodWeightedAverage = "weighted_average"

// valuationIDChunk bounds an $in list (the repository caps it at 500).
const valuationIDChunk = 500

// InventoryValuationEngine values on-hand stock at the moving average cost.
type InventoryValuationEngine struct {
	deps pluginkit.ServiceDeps
}

func NewInventoryValuationEngine(deps pluginkit.ServiceDeps) *InventoryValuationEngine {
	return &InventoryValuationEngine{deps: deps}
}

// CalculateInventoryValuation values the company's on-hand stock (one product
// or warehouse when filtered) at the moving average cost: a variant's stock at
// the variant's cost (the product's when it has none), so a product with
// variants is valued at the quantity-weighted average of its variants' costs.
// Negative on-hand is valued (negatively) at its cost, as the ledger holds it.
// Without a warehouse filter, the quantities and values include the stock in
// transit between warehouses (also reported on its own per item).
func (e *InventoryValuationEngine) CalculateInventoryValuation(
	ctx context.Context,
	req types.CalculateInventoryValuationRequest,
) (*types.CalculateInventoryValuationResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.InventoryValuationEngine.CalculateInventoryValuation")
	defer span.End()
	if m := strings.TrimSpace(req.Method); m != "" && m != valuationMethodWeightedAverage {
		return nil, apperr.Validation("inventory is valued at the moving weighted average cost; method must be weighted_average")
	}
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	repo := e.deps.CRUD

	decimals, err := plugincaps.CompanyDecimals(ctx, repo, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	scope := map[string]any{"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID}
	baseLevelFilters := map[string]any{"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID}
	if req.WarehouseID != "" {
		baseLevelFilters["warehouse_id"] = req.WarehouseID
	}
	baseLevelFilters["__fields"] = []string{"product_id", "product_variant_id", "quantity_on_hand"}
	var levels []map[string]any
	if len(req.ProductIDs) > 0 {
		for chunk := range slices.Chunk(req.ProductIDs, valuationIDChunk) {
			part, err := listAllRows(ctx, repo, "StockLevel", withFilter(baseLevelFilters, "product_id", map[string]any{"$in": chunk}))
			if err != nil {
				return nil, logging.LogInfraErrorAndReturn(ctx, "inventory.valuation.list_levels_failed", "inventory.valuation", "list_levels", err)
			}
			levels = append(levels, part...)
		}
	} else {
		if req.ProductID != "" {
			baseLevelFilters["product_id"] = req.ProductID
		}
		var err error
		levels, err = listAllRows(ctx, repo, "StockLevel", baseLevelFilters)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "inventory.valuation.list_levels_failed", "inventory.valuation", "list_levels", err)
		}
	}
	onHand := map[string]float64{}
	var productIDs []string
	for _, l := range levels {
		pid := conv.AsString(l["product_id"])
		if pid == "" {
			continue
		}
		if _, seen := onHand[pid]; !seen {
			productIDs = append(productIDs, pid)
		}
		onHand[pid] += conv.ToFloat64(l["quantity_on_hand"])
	}
	// Stock shipped on a transfer and not yet received is in no warehouse but
	// still the company's: the company-wide valuation counts it at the cost it
	// left at, as the inventory account does. A warehouse's valuation leaves
	// it out, and so does measuring a stock change (it cannot move it).
	var transit []inTransitLine
	if req.WarehouseID == "" && len(req.ProductIDs) == 0 {
		if transit, err = listInTransitStock(ctx, repo, scope, req.ProductID); err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "inventory.valuation.in_transit_failed", "inventory.valuation", "list_in_transit", err)
		}
		for _, t := range transit {
			if _, seen := onHand[t.productID]; !seen {
				productIDs = append(productIDs, t.productID)
				onHand[t.productID] = 0
			}
		}
	}
	costs, err := loadAverageCosts(ctx, repo, scope, productIDs)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "inventory.valuation.costs_failed", "inventory.valuation", "load_costs", err)
	}
	// Every stock row is valued at its own cost (a variant's, else the
	// product's), negative rows included: a sale below zero already took its
	// cost out of the inventory account, so the stock it owes is worth that
	// much less until it is received. Valued at zero instead, the receipt that
	// covers it would put the difference to purchase price variance and the
	// inventory account would drift from the valuation.
	value := map[string]float64{}
	for _, l := range levels {
		pid := conv.AsString(l["product_id"])
		if pid == "" {
			continue
		}
		value[pid] += conv.ToFloat64(l["quantity_on_hand"]) * costs.unitCost(pid, conv.AsString(l["product_variant_id"]))
	}
	transitQty, transitValue := map[string]float64{}, map[string]float64{}
	for _, t := range transit {
		unit := t.unitCost
		if !t.hasCost {
			unit = costs.unitCost(t.productID, t.variantID)
		}
		transitQty[t.productID] += t.quantity
		transitValue[t.productID] += t.quantity * unit
		onHand[t.productID] += t.quantity
		value[t.productID] += t.quantity * unit
	}

	items := make([]types.ValuationItemDTO, 0, len(productIDs))
	var total float64
	for _, pid := range productIDs {
		qty := onHand[pid]
		v := money.Round(value[pid], decimals)
		unit := costs.product[pid]
		if qty != 0 {
			unit = value[pid] / qty
		}
		total += v
		items = append(items, types.ValuationItemDTO{
			ProductID:          pid,
			Method:             valuationMethodWeightedAverage,
			TotalQuantity:      qty,
			TotalValuation:     v,
			UnitCost:           math.Round(unit*10000) / 10000,
			InTransitQuantity:  transitQty[pid],
			InTransitValuation: money.Round(transitValue[pid], decimals),
		})
	}
	return &types.CalculateInventoryValuationResponse{
		Method:         valuationMethodWeightedAverage,
		Items:          items,
		TotalValuation: money.Round(total, decimals),
		ProductCount:   len(items),
	}, nil
}

// averageCosts are the moving average unit costs of products and variants.
type averageCosts struct {
	product map[string]float64
	variant map[string]float64
}

func storedAverageCost(raw any) (float64, bool, error) {
	if raw == nil {
		return 0, false, nil
	}
	cost, ok := conv.AsFloat64(raw)
	if !ok || cost < 0 || !validate.NumericFitsScale(cost, 10, 4) {
		return 0, false, apperr.Conflict("stock cost basis is invalid")
	}
	return cost, true, nil
}

// unitCost is the variant's cost, the product's when the variant has none.
func (c averageCosts) unitCost(productID, variantID string) float64 {
	cost, _ := c.unitCostWithPresence(productID, variantID)
	return cost
}

func (c averageCosts) unitCostWithPresence(productID, variantID string) (float64, bool) {
	if variantID != "" {
		if cost, found := c.variant[variantID]; found {
			return cost, true
		}
	}
	cost, found := c.product[productID]
	return cost, found
}

// loadAverageCosts loads the cost_price of the products and their variants.
func loadAverageCosts(ctx context.Context, repo plugincaps.CRUDPort, scope map[string]any, productIDs []string) (averageCosts, error) {
	out := averageCosts{product: make(map[string]float64, len(productIDs)), variant: map[string]float64{}}
	for start := 0; start < len(productIDs); start += valuationIDChunk {
		chunk := productIDs[start:min(start+valuationIDChunk, len(productIDs))]
		ids := make([]any, 0, len(chunk))
		for _, id := range chunk {
			ids = append(ids, id)
		}
		// Archived items still hold stock (a return of an item archived after
		// it sold out); they are valued at their own cost all the same.
		productFilters := withArchived(withFilter(scope, "id", map[string]any{"$in": ids}))
		productFilters["__fields"] = []string{"id", "cost_price"}
		products, err := listAllRows(ctx, repo, "Product", productFilters)
		if err != nil {
			return out, err
		}
		for _, p := range products {
			cost, present, err := storedAverageCost(p["cost_price"])
			if err != nil {
				return out, err
			}
			if present {
				out.product[conv.AsString(p["id"])] = cost
			}
		}
		variantFilters := withArchivedVariant(withFilter(scope, "product_id", map[string]any{"$in": ids}))
		variantFilters["__fields"] = []string{"id", "cost_price"}
		variants, err := listAllRows(ctx, repo, "ProductVariant", variantFilters)
		if err != nil {
			return out, err
		}
		for _, v := range variants {
			cost, present, err := storedAverageCost(v["cost_price"])
			if err != nil {
				return out, err
			}
			if present {
				out.variant[conv.AsString(v["id"])] = cost
			}
		}
	}
	return out, nil
}

func withFilter(scope map[string]any, key string, value any) map[string]any {
	out := make(map[string]any, len(scope)+2)
	for k, v := range scope {
		out[k] = v
	}
	out[key] = value
	out["__skip_total"] = true
	return out
}

// valuationMaxRows caps listAllRows pagination so runaway or cancelled scans
// fail cleanly rather than exhausting memory or hitting repository offset limits.
var valuationMaxRows = 100_000

// listAllRows pages through every row matching filters up to valuationMaxRows.
func listAllRows(ctx context.Context, repo plugincaps.CRUDPort, entity string, filters map[string]any) ([]map[string]any, error) {
	ctx = pagination.WithScan(ctx)
	pageSize := pagination.ScanPageSize
	var all []map[string]any
	for offset := int32(0); ; offset += pageSize {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("list %s: %w", entity, err)
		}
		rows, err := repo.ListData(ctx, entity, filters, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", entity, err)
		}
		all = append(all, rows...)
		if int32(len(rows)) < pageSize {
			return all, nil
		}
		if valuationMaxRows > 0 && len(all) >= valuationMaxRows {
			return nil, fmt.Errorf("list %s: exceeded safety row limit (%d)", entity, valuationMaxRows)
		}
	}
}
