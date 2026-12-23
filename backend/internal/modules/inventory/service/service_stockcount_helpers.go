package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func stockCountInScope(countRow map[string]any, resolved tenant.ResolvedScope) bool {
	if countRow == nil {
		return false
	}
	if resolved.TenantID != "" && conv.AsString(countRow["tenant_id"]) != resolved.TenantID {
		return false
	}
	if resolved.CompanyID != "" && conv.AsString(countRow["company_id"]) != resolved.CompanyID {
		return false
	}
	return true
}

// scopedEntityFilter is a List/ListForUpdate filter for one row in the
// resolved tenant and company, so inventory writes do not rely on RLS alone.
func scopedEntityFilter(resolved tenant.ResolvedScope, id string) map[string]any {
	return scopedParentFilter(resolved, "id", id)
}

func scopedParentFilter(resolved tenant.ResolvedScope, key, id string) map[string]any {
	filters := map[string]any{key: id}
	if resolved.TenantID != "" {
		filters["tenant_id"] = resolved.TenantID
	}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}
	return filters
}

func stockCountApprovableStatus(status string) bool {
	return status == "completed"
}

func loadStockCountItems(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	stockCountID string,
	resolved tenant.ResolvedScope,
) ([]map[string]any, error) {
	const pageSize int32 = 200
	var items []map[string]any
	filters := scopedParentFilter(resolved, "stock_count_id", stockCountID)
	for offset := int32(0); ; offset += pageSize {
		page, _, listErr := repo.List(ctx, "StockCountItem", filters, pageSize, offset)
		if listErr != nil {
			return nil, listErr
		}
		items = append(items, page...)
		if len(page) < int(pageSize) {
			break
		}
	}
	return items, nil
}

// stockCountItemVariance is counted minus expected for one count line (both
// recorded by createStockCount).
func stockCountItemVariance(item map[string]any) (float64, error) {
	counted, valid := conv.AsFloat64(item["counted_quantity"])
	if !valid || counted < 0 {
		return 0, apperr.Validation("stock count line has an invalid counted quantity")
	}
	expected, valid := conv.AsFloat64(item["expected_quantity"])
	if !valid {
		return 0, apperr.Validation("stock count line has an invalid expected quantity")
	}
	variance, valid := conv.AsFloat64(counted - expected)
	if !valid {
		return 0, apperr.Validation("stock count variance exceeds the supported range")
	}
	return variance, nil
}

// movedStockLines keeps the lines AtomicStockUpdate applied, each at the unit
// cost its stock moved at (read under the product's cost lock, so a receipt
// committing meanwhile cannot leave the journal at another cost than the
// stock). It skips the lines of products that do not track inventory: no
// stock moved, so there is no inventory value to book.
func movedStockLines(lines []types.StockUpdateItem, updated []types.AtomicStockUpdateItemResponse) []types.StockUpdateItem {
	moved := make(map[types.StockKey]float64, len(updated))
	for _, u := range updated {
		moved[types.StockKey{ProductID: u.ProductID, VariantID: u.VariantID, WarehouseID: u.WarehouseID}] = u.UnitCost
	}
	out := lines[:0:0]
	for _, l := range lines {
		if cost, ok := moved[types.StockKey{ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: l.WarehouseID}]; ok {
			l.UnitCost = cost
			out = append(out, l)
		}
	}
	return out
}

// stockCountVarianceLines turns count lines into stock deltas for the count's
// warehouse, rejecting ambiguous duplicate product/variant lines. A line
// nobody counted keeps its stock.
func stockCountVarianceLines(items []map[string]any, warehouseID string) ([]types.StockUpdateItem, error) {
	var out []types.StockUpdateItem
	seen := map[types.StockKey]bool{}
	for _, item := range items {
		if lineNotCounted(item) {
			continue
		}
		productID := conv.AsString(item["product_id"])
		if productID == "" {
			return nil, apperr.Validation("stock count line has no product")
		}
		variantID := conv.AsString(item["product_variant_id"])
		key := types.StockKey{ProductID: productID, VariantID: variantID, WarehouseID: warehouseID}
		if seen[key] {
			return nil, apperr.Validation("stock count has duplicate product and variant lines")
		}
		seen[key] = true
		variance, err := stockCountItemVariance(item)
		if err != nil {
			return nil, err
		}
		if variance == 0 {
			continue
		}
		out = append(out, types.StockUpdateItem{
			ProductID:      productID,
			VariantID:      variantID,
			WarehouseID:    warehouseID,
			QuantityChange: variance,
		})
	}
	return out, nil
}
