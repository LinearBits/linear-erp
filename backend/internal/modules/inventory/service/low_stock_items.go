package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	lowStockDefaultLimit = 10
	lowStockMaxLimit     = 500
)

// lowStockItemsSQL lists the company's sellable stock items at or below their
// reorder threshold (productfields.LowStockProductsCTE, catalog's items in $5),
// lowest stock first, over the caller's branches ($6), with the count of items
// and of their products.
var lowStockItemsSQL = productfields.LowStockProductsInCTE(5, 6) + `
	SELECT product_id, COALESCE(variant_id, ''), name, COALESCE(variant_name, ''), sku,
		on_hand::float8, threshold::float8, COALESCE(warehouse_id, ''),
		COALESCE((SELECT w.name FROM warehouses w WHERE w.id = items.warehouse_id AND w.tenant_id = $1), ''),
		0::bigint AS low_items, COUNT(*) OVER () AS item_count,
		(SELECT COUNT(*) FROM low_products p WHERE cardinality($4::text[]) = 0 OR p.product_id = ANY($4::text[])) AS product_count
	FROM items
	WHERE ` + productfields.LowStockItemCondition + `
		AND (cardinality($4::text[]) = 0 OR product_id = ANY($4::text[]))
	ORDER BY on_hand ASC, name ASC, variant_name ASC NULLS FIRST
	LIMIT $3`

// lowStockProductsSQL is one row per product with a low item, shown by its
// lowest item, with how many of its items are low; the counts are the same.
var lowStockProductsSQL = productfields.LowStockProductsInCTE(5, 6) + `
	SELECT product_id, COALESCE(variant_id, ''), name, COALESCE(variant_name, ''), sku,
		on_hand::float8, threshold::float8, COALESCE(warehouse_id, ''),
		COALESCE((SELECT w.name FROM warehouses w WHERE w.id = low_products.warehouse_id AND w.tenant_id = $1), ''),
		low_items, SUM(low_items) OVER ()::bigint AS item_count,
		COUNT(*) OVER () AS product_count
	FROM low_products
	WHERE cardinality($4::text[]) = 0 OR product_id = ANY($4::text[])
	ORDER BY on_hand ASC, name ASC, product_id ASC
	LIMIT $3`

// GetLowStockItems returns the low sellable items (or, ByProduct, their
// products) and both counts. ProductCount is the low-stock figure the
// dashboard, reports and inventory hub show. A reorder rule of the company's
// own decides what is low, here as there.
func (s *DefaultService) GetLowStockItems(ctx context.Context, req types.GetLowStockItemsRequest) (*types.GetLowStockItemsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetLowStockItems")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.BadRequest("company scope is required: select a company first")
	}
	limit := req.Limit
	if limit <= 0 {
		limit = lowStockDefaultLimit
	}
	if limit > lowStockMaxLimit {
		limit = lowStockMaxLimit
	}
	out := &types.GetLowStockItemsResponse{Items: []types.LowStockItem{}}
	pool := s.deps.ReadPool
	if pool == nil {
		return nil, apperr.Internal("low stock items: read pool unavailable", nil)
	}
	query := lowStockItemsSQL
	if req.ByProduct {
		query = lowStockProductsSQL
	}
	productIDs := req.ProductIDs
	if productIDs == nil {
		productIDs = []string{}
	}
	readCtx := pluginkit.ReadCtx(ctx)
	// Catalog lists the sellable items; without catalog there are none.
	stocked, err := StockedItems(readCtx, s.stockFacts, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "low_stock_items.stocked_items", err)
	}
	if len(stocked) == 0 {
		return out, nil
	}
	// Whoever is held to some branches sees what is low there.
	var branches []string
	if held, limited := plugincaps.BranchLimit(ctx, s.auth, "stocklevel", plugincaps.ActionView); limited {
		branches = append([]string{}, held...)
	}
	items, answers, err := RuledItemsParam(readCtx, pool, resolved.TenantID, resolved.CompanyID, stocked, branches)
	if err != nil {
		return nil, s.LogInfraError(ctx, "low_stock_items.ruled_items", err)
	}
	rows, err := pool.Query(readCtx, query, resolved.TenantID, resolved.CompanyID, limit, productIDs, items, branches)
	if err != nil {
		return nil, s.LogInfraError(ctx, "low_stock_items.query", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item types.LowStockItem
		if err := rows.Scan(&item.ProductID, &item.VariantID, &item.Name, &item.VariantName, &item.SKU,
			&item.OnHand, &item.Threshold, &item.WarehouseID, &item.WarehouseName, &item.LowItems, &out.ItemCount, &out.ProductCount); err != nil {
			return nil, s.LogInfraError(ctx, "low_stock_items.scan", err)
		}
		advice := answers.Advice(ctx, types.StockKey{ProductID: item.ProductID, VariantID: item.VariantID, WarehouseID: item.WarehouseID})
		item.SuggestedQuantity, item.Priority = advice.SuggestedQuantity, advice.Priority
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, s.LogInfraError(ctx, "low_stock_items.rows", err)
	}
	out.Count = out.ItemCount
	if req.ByProduct {
		out.Count = out.ProductCount
	}
	return out, nil
}
