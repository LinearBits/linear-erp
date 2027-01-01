package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// registerWarehouseID is the warehouse the register sells from: its own,
// else the company's default warehouse (the oldest active one, the one a
// sale falls back to).
func (s *DefaultService) registerWarehouseID(ctx context.Context, resolved tenant.ResolvedScope, reg *types.Register) (string, error) {
	if reg != nil && strings.TrimSpace(reg.WarehouseID) != "" {
		return strings.TrimSpace(reg.WarehouseID), nil
	}
	if s.inventoryLookup == nil {
		return "", nil
	}
	id, err := defaultwarehouse.ID(ctx, resolved.CompanyID, s.inventoryLookup.ListWarehouses)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "pos.register_stock.warehouse_failed", "pos.service", "list_warehouses", err)
	}
	return id, nil
}

// registerStock is the on-hand stock in one warehouse, per product (all its
// rows, variants included) and per variant.
type registerStock struct {
	product map[string]float64
	variant map[string]float64
}

// loadRegisterStock reads the warehouse's stock levels of the products.
func (s *DefaultService) loadRegisterStock(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	warehouseID string,
	productIDs []string,
) (registerStock, error) {
	out := registerStock{product: map[string]float64{}, variant: map[string]float64{}}
	if warehouseID == "" || len(productIDs) == 0 {
		return out, nil
	}
	for _, chunk := range productIDChunks(productIDs) {
		filters := map[string]any{
			"tenant_id":    resolved.TenantID,
			"company_id":   resolved.CompanyID,
			"warehouse_id": warehouseID,
			"product_id":   map[string]any{"$in": chunk},
			"__skip_total": true,
			"__fields":     []string{"product_id", "product_variant_id", "quantity_on_hand"},
		}
		batch := pagination.ScanPageSize
		for offset := int32(0); ; offset += batch {
			rows, _, err := s.inventoryLookup.ListStockLevels(pagination.WithScan(ctx), filters, batch, offset)
			if err != nil {
				return out, logging.LogInfraErrorAndReturn(ctx, "pos.register_stock.levels_failed", "pos.service", "list_stock_levels", err)
			}
			for _, row := range rows {
				qty := conv.ToFloat64(row["quantity_on_hand"])
				out.product[conv.AsString(row["product_id"])] += qty
				if vid := conv.AsString(row["product_variant_id"]); vid != "" {
					out.variant[vid] += qty
				}
			}
			if len(rows) < int(batch) {
				break
			}
		}
	}
	return out, nil
}

// productIDChunk bounds one $in list: the entity filter refuses more than 500
// values, and the init payload's products and its variants' products together
// can name more than that.
const productIDChunk = 200

func productIDChunks(ids []string) [][]string {
	var out [][]string
	for start := 0; start < len(ids); start += productIDChunk {
		out = append(out, ids[start:min(start+productIDChunk, len(ids))])
	}
	return out
}

// productsWithVariants returns which of the products have variants.
func (s *DefaultService) productsWithVariants(ctx context.Context, resolved tenant.ResolvedScope, productIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, chunk := range productIDChunks(productIDs) {
		filters := map[string]any{
			"tenant_id":    resolved.TenantID,
			"company_id":   resolved.CompanyID,
			"product_id":   map[string]any{"$in": chunk},
			"__skip_total": true,
			"__fields":     []string{"product_id"},
		}
		batch := pagination.ScanPageSize
		for offset := int32(0); ; offset += batch {
			rows, _, err := s.catalogLookup.ListVariantRecords(pagination.WithScan(ctx), filters, batch, offset)
			if err != nil {
				return out, logging.LogInfraErrorAndReturn(ctx, "pos.register_stock.variants_failed", "pos.service", "list_variants", err)
			}
			for _, row := range rows {
				out[conv.AsString(row["product_id"])] = true
			}
			if len(rows) < int(batch) {
				break
			}
		}
	}
	return out, nil
}

// applyRegisterStock sets the payload's stock to the on-hand stock in the
// register's warehouse (what the terminal can sell) and marks the products
// that have variants, which sell only as a variant.
func (s *DefaultService) applyRegisterStock(ctx context.Context, resolved tenant.ResolvedScope, payload *types.PosInitPayload) error {
	if len(payload.Products) == 0 && len(payload.Variants) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var productIDs []string
	for _, p := range payload.Products {
		if !seen[p.ID] {
			seen[p.ID] = true
			productIDs = append(productIDs, p.ID)
		}
	}
	for _, v := range payload.Variants {
		if !seen[v.ProductID] {
			seen[v.ProductID] = true
			productIDs = append(productIDs, v.ProductID)
		}
	}
	warehouseID, err := s.registerWarehouseID(ctx, resolved, payload.Register)
	if err != nil {
		return err
	}
	stock, err := s.loadRegisterStock(ctx, resolved, warehouseID, productIDs)
	if err != nil {
		return err
	}
	withVariants, err := s.productsWithVariants(ctx, resolved, productIDs)
	if err != nil {
		return err
	}
	payload.StockWarehouseID = warehouseID
	for i := range payload.Products {
		payload.Products[i].StockQuantity = stock.product[payload.Products[i].ID]
		payload.Products[i].HasVariants = withVariants[payload.Products[i].ID]
	}
	for i := range payload.Variants {
		payload.Variants[i].StockQuantity = stock.variant[payload.Variants[i].ID]
	}
	return nil
}

// applyVariantRegisterStock sets the variants' stock to their on-hand stock
// in the register's warehouse.
func (s *DefaultService) applyVariantRegisterStock(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	registerID, productID string,
	variants []types.ProductVariant,
) error {
	if len(variants) == 0 {
		return nil
	}
	var reg *types.Register
	if strings.TrimSpace(registerID) != "" {
		loaded, err := s.loadRegisterForPosScope(ctx, registerID, resolved)
		if err != nil {
			return err
		}
		reg = loaded
	}
	warehouseID, err := s.registerWarehouseID(ctx, resolved, reg)
	if err != nil {
		return err
	}
	stock, err := s.loadRegisterStock(ctx, resolved, warehouseID, []string{productID})
	if err != nil {
		return err
	}
	for i := range variants {
		variants[i].StockQuantity = stock.variant[variants[i].ID]
	}
	return nil
}
