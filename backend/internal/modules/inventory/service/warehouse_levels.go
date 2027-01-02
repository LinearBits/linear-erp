package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	warehouseLevelEntity = "ProductWarehouseSetting"
	maxBinLength         = 40
	maxWarehouseLevels   = 200
)

// newWarehouseLevelService is what each warehouse wants of each item: its
// reorder level, its maximum and the bin (product_warehouse_settings).
func newWarehouseLevelService(deps pluginkit.ServiceDeps) crud.Service {
	check := func(ctx context.Context, id string, data map[string]any) error {
		return checkWarehouseLevel(ctx, deps.CRUD, id, data)
	}
	cfg := crud.EntityConfigFor(warehouseLevelEntity, "inventory")
	cfg.NoArchivable, cfg.NoVoidable = true, true
	cfg.NormalizeCreate = normalizeWarehouseLevel
	cfg.NormalizeUpdate = func(ctx context.Context, _ string, patch map[string]any) error {
		return normalizeWarehouseLevel(ctx, patch)
	}
	cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error { return check(ctx, "", data) }
	cfg.BeforeUpdate = check
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

// normalizeWarehouseLevel validates the fields sent for a warehouse's levels.
// An empty level leaves the warehouse to the product's own.
func normalizeWarehouseLevel(_ context.Context, data map[string]any) error {
	for _, field := range []string{"product_variant_id", "bin_location"} {
		entityplugin.NormalizeNullableString(data, field)
	}
	if bin := conv.AsString(data["bin_location"]); len([]rune(bin)) > maxBinLength {
		return apperr.Validation("a bin has at most 40 characters").WithDetails(map[string]any{"field": "bin_location"})
	}
	for _, f := range []struct{ field, label string }{{"reorder_level", "the reorder level"}, {"max_stock_level", "the maximum"}} {
		value, sent := data[f.field]
		if !sent {
			continue
		}
		if entityplugin.IsBlank(value) {
			data[f.field] = nil
			continue
		}
		level, ok := conv.AsFloat64(value)
		if !ok || level < 0 || !validate.NumericFitsScale(level, 10, 4) {
			return apperr.Validation(f.label + " must be zero or more, with at most four decimals").
				WithDetails(map[string]any{"field": f.field})
		}
		data[f.field] = level
	}
	return nil
}

// checkWarehouseLevel validates a whole row before it is saved: the item and
// the warehouse are the company's, the maximum is not under the reorder level,
// and the item has no other row in the warehouse.
func checkWarehouseLevel(ctx context.Context, port plugincaps.CRUDPort, id string, data map[string]any) error {
	warehouseID, productID, variantID := conv.AsString(data["warehouse_id"]), conv.AsString(data["product_id"]), conv.AsString(data["product_variant_id"])
	if data["max_stock_level"] != nil && conv.ToFloat64(data["max_stock_level"]) < conv.ToFloat64(data["reorder_level"]) {
		return apperr.Validation("the maximum must be at least the reorder level").WithDetails(map[string]any{"field": "max_stock_level"})
	}
	for _, ref := range []struct{ entity, id, missing string }{
		{"Warehouse", warehouseID, "the warehouse was not found"},
		{"Product", productID, "the product was not found"},
	} {
		row, err := port.Get(ctx, ref.entity, ref.id)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if row == nil {
			return apperr.Validation(ref.missing)
		}
	}
	if variantID != "" {
		variant, err := port.Get(ctx, "ProductVariant", variantID)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if variant == nil || conv.AsString(variant["product_id"]) != productID {
			return apperr.Validation("choose a variant of this product, or leave it empty for all of them").
				WithDetails(map[string]any{"field": "product_variant_id"})
		}
	}
	rows, err := warehouseLevelRows(ctx, port, map[string]any{"product_id": productID, "warehouse_id": warehouseID})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if other := conv.AsString(row["id"]); other != id && other != conv.AsString(data["id"]) && conv.AsString(row["product_variant_id"]) == variantID {
			return apperr.Conflict("this item already has levels for that warehouse; change those")
		}
	}
	return nil
}

func warehouseLevelRows(ctx context.Context, port plugincaps.CRUDPort, filters map[string]any) ([]map[string]any, error) {
	const pageSize int32 = 500
	var out []map[string]any
	for offset := int32(0); ; offset += pageSize {
		page, err := port.ListData(ctx, warehouseLevelEntity, filters, pageSize, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if int32(len(page)) < pageSize {
			return out, nil
		}
	}
}

// WarehouseLevels lists and writes the levels one row at a time.
func (s *DefaultService) WarehouseLevels() crud.Service {
	return s.warehouseLevels
}

// SaveWarehouseLevels writes the levels of one item in the warehouses the
// request lists, in one transaction. A warehouse left without a level, a
// maximum and a bin goes back to the product's own level; one that is not
// listed stays as it is.
func (s *DefaultService) SaveWarehouseLevels(ctx context.Context, req types.SaveWarehouseLevelsRequest) (*types.SaveWarehouseLevelsResponse, error) {
	productID, variantID := strings.TrimSpace(req.ProductID), strings.TrimSpace(req.VariantID)
	if productID == "" {
		return nil, apperr.Validation("product_id is required")
	}
	if len(req.Levels) == 0 || len(req.Levels) > maxWarehouseLevels {
		return nil, apperr.Validation("send the levels of 1 to 200 warehouses")
	}
	branches, limited := plugincaps.BranchLimit(ctx, s.auth, "stocklevel", plugincaps.ActionEdit)
	seen := map[string]bool{}
	for i := range req.Levels {
		id := strings.TrimSpace(req.Levels[i].WarehouseID)
		if id == "" || seen[id] {
			return nil, apperr.Validation("name each warehouse once")
		}
		if limited && !slices.Contains(branches, id) {
			return nil, apperr.Forbidden("this warehouse is not one of your branches")
		}
		req.Levels[i].WarehouseID, seen[id] = id, true
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	out := &types.SaveWarehouseLevelsResponse{}
	err = db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		// One save of a product at a time, so two of the same warehouse meet
		// each other's row instead of the unique index.
		products, _, err := s.Repo().ListForUpdate(txCtx, "Product", map[string]any{
			"id": productID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(products) == 0 {
			return apperr.NotFound("Product", productID)
		}
		stored := map[string]map[string]any{}
		rows, err := warehouseLevelRows(txCtx, s.Repo(), map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "product_id": productID,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if conv.AsString(row["product_variant_id"]) == variantID {
				stored[conv.AsString(row["warehouse_id"])] = row
			}
		}
		for _, level := range req.Levels {
			if err := s.saveWarehouseLevel(txCtx, productID, variantID, level, conv.AsString(stored[level.WarehouseID]["id"])); err != nil {
				return err
			}
			out.Saved++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	return out, nil
}

func (s *DefaultService) saveWarehouseLevel(ctx context.Context, productID, variantID string, level types.WarehouseLevel, id string) error {
	values := map[string]any{"bin_location": strings.TrimSpace(level.BinLocation), "reorder_level": nil, "max_stock_level": nil}
	empty := values["bin_location"] == ""
	for field, value := range map[string]*float64{"reorder_level": level.ReorderLevel, "max_stock_level": level.MaxStockLevel} {
		if value != nil {
			values[field], empty = *value, false
		}
	}
	var err error
	switch {
	case empty && id == "":
	case empty:
		err = s.warehouseLevels.Delete(ctx, id)
	case id != "":
		_, err = s.warehouseLevels.Update(ctx, id, values)
	default:
		values["warehouse_id"], values["product_id"] = level.WarehouseID, productID
		if variantID != "" {
			values["product_variant_id"] = variantID
		}
		_, err = s.warehouseLevels.Create(ctx, values)
	}
	return err
}

// warehouseLevel is what a warehouse wants of an item: the level at or below
// which it is low, and the most it is to hold (0: no maximum above the level).
type warehouseLevel struct{ reorder, maximum float64 }

// warehouseLevelsOf are the levels that count for items, by item and
// warehouse: a variant's row before its product's.
func warehouseLevelsOf(ctx context.Context, port plugincaps.CRUDPort, items []stockItem) (map[types.StockKey]warehouseLevel, error) {
	var products []string
	for _, item := range items {
		if !slices.Contains(products, item.productID) {
			products = append(products, item.productID)
		}
	}
	scope := tenant.FromContext(ctx)
	var rows []map[string]any
	for chunk := range slices.Chunk(products, valuationIDChunk) {
		part, err := warehouseLevelRows(ctx, port, map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "product_id": map[string]any{"$in": chunk},
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, part...)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := map[types.StockKey]warehouseLevel{}
	for _, own := range []bool{false, true} {
		for _, row := range rows {
			variantID := conv.AsString(row["product_variant_id"])
			if row["reorder_level"] == nil || (variantID != "") != own {
				continue
			}
			level := warehouseLevel{reorder: conv.ToFloat64(row["reorder_level"]), maximum: conv.ToFloat64(row["max_stock_level"])}
			if level.maximum <= level.reorder {
				level.maximum = 0
			}
			for _, item := range items {
				if item.productID == conv.AsString(row["product_id"]) && (!own || item.variantID == variantID) {
					out[types.StockKey{ProductID: item.productID, VariantID: item.variantID, WarehouseID: conv.AsString(row["warehouse_id"])}] = level
				}
			}
		}
	}
	return out, nil
}
