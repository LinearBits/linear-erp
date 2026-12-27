package inventory

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// reorderItemsSQL lists the items that are low (productfields.LowStockItemsCTE,
// catalog's items in $3, over the warehouses in $4) with the company's figures,
// and whether a warehouse is low by its own level.
var reorderItemsSQL = productfields.LowStockItemsCTE(3, 4) + `
	SELECT t.product_id, COALESCE(t.variant_id, ''), t.name, COALESCE(t.variant_name, ''), t.sku,
		t.on_hand::float8, GREATEST(t.threshold, 0)::float8, s.item_key IS NOT NULL
	FROM totals t
	LEFT JOIN shortest s ON s.item_key = t.product_id || '|' || COALESCE(t.variant_id, '')
	WHERE s.item_key IS NOT NULL OR (t.threshold > 0 AND t.on_hand <= t.threshold)
	ORDER BY t.name, t.variant_name NULLS FIRST, t.product_id, t.variant_id`

// reorderWarehousesSQL is what each working warehouse holds, expects and wants
// of the items $5 ("product|variant", the variant empty for a product without
// variants).
var reorderWarehousesSQL = productfields.LowStockItemsCTE(3, 4) + `,
	wanted AS (
		SELECT product_id, variant_id, product_id || '|' || COALESCE(variant_id, '') AS item_key
		FROM stocked WHERE product_id || '|' || COALESCE(variant_id, '') = ANY($5::text[])
	),
	held AS (
		SELECT w.item_key, l.warehouse_id, SUM(COALESCE(l.quantity_on_hand, 0)) AS on_hand,
			SUM(COALESCE(l.quantity_available, 0)) AS available, 0::numeric AS incoming
		FROM wanted w
		JOIN stock_levels l ON l.tenant_id = $1 AND l.company_id = $2 AND l.product_id = w.product_id AND l.deleted_at IS NULL
			AND (w.variant_id IS NULL OR l.product_variant_id = w.variant_id)
		GROUP BY 1, 2
		UNION ALL
		SELECT w.item_key, t.to_warehouse_id, 0, 0, SUM(GREATEST(i.quantity - COALESCE(i.received_quantity, 0), 0))
		FROM wanted w
		JOIN stock_transfer_items i ON i.tenant_id = $1 AND i.company_id = $2 AND i.product_id = w.product_id AND i.deleted_at IS NULL
			AND (w.variant_id IS NULL OR i.product_variant_id = w.variant_id)
		JOIN stock_transfers t ON t.id = i.stock_transfer_id AND t.tenant_id = i.tenant_id AND t.deleted_at IS NULL
			AND t.status IN ('draft', 'in_transit')
		GROUP BY 1, 2
		UNION ALL
		SELECT item_key, warehouse_id, 0, 0, 0 FROM warehouse_levels WHERE item_key = ANY($5::text[])
	)
	SELECT h.item_key, h.warehouse_id, SUM(h.on_hand)::float8, SUM(h.available)::float8, SUM(h.incoming)::float8,
		GREATEST(MAX(l.threshold), 0)::float8, COALESCE(MAX(l.max_stock), 0)::float8
	FROM held h
	JOIN warehouses wh ON wh.id = h.warehouse_id AND wh.tenant_id = $1 AND wh.company_id = $2 AND wh.deleted_at IS NULL
		AND COALESCE(wh.is_active, true) AND NOT COALESCE(wh.archived, false)
	LEFT JOIN warehouse_levels l ON l.item_key = h.item_key AND l.warehouse_id = h.warehouse_id
	WHERE $4::text[] IS NULL OR h.warehouse_id = ANY($4::text[])
	GROUP BY h.item_key, h.warehouse_id
	ORDER BY h.item_key, h.warehouse_id`

// NewReorderPort returns the inventory.reorder capability over pool, on the
// sellable items catalog lists (catalog.stock_facts). It reads on the
// transaction carried by ctx, when there is one.
func NewReorderPort(pool db.Pool, catalog service.StockFactsSource) plugincaps.InventoryReorderPort {
	return &reorderPort{pool: pool, catalog: catalog}
}

type reorderPort struct {
	pool    db.Pool
	catalog service.StockFactsSource
}

func (p *reorderPort) ReorderItems(ctx context.Context, q plugincaps.ReorderQuery) ([]plugincaps.ReorderItem, error) {
	if p == nil || p.pool == nil {
		return nil, nil
	}
	stocked, err := service.StockedItems(ctx, p.catalog, q.TenantID, q.CompanyID)
	if err != nil || len(stocked) == 0 {
		return nil, err
	}
	branches := branchesOf(q)
	items, answers, err := service.RuledItemsParam(ctx, postgres.Querier(ctx, p.pool), q.TenantID, q.CompanyID, stocked, branches)
	if err != nil {
		return nil, err
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, reorderItemsSQL, q.TenantID, q.CompanyID, items, branches)
	if err != nil {
		return nil, fmt.Errorf("list low items: %w", err)
	}
	defer rows.Close()
	var out []plugincaps.ReorderItem
	var keys []string
	at := map[string]int{}
	for rows.Next() {
		var item plugincaps.ReorderItem
		var perWarehouse bool
		if err := rows.Scan(&item.ProductID, &item.VariantID, &item.Name, &item.VariantName, &item.SKU,
			&item.OnHand, &item.Threshold, &perWarehouse); err != nil {
			return nil, fmt.Errorf("list low items: %w", err)
		}
		key := types.StockKey{ProductID: item.ProductID, VariantID: item.VariantID}
		if answers[key].HeldBack {
			item.HeldBack, item.Threshold = true, answers[key].Level
		}
		if item.Low() {
			advice := answers.Advice(ctx, key)
			item.SuggestedQuantity, item.Priority = advice.SuggestedQuantity, advice.Priority
		}
		if perWarehouse {
			itemKey := item.ProductID + "|" + item.VariantID
			keys, at[itemKey] = append(keys, itemKey), len(out)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list low items: %w", err)
	}
	rows.Close()
	if len(keys) == 0 {
		return out, nil
	}
	stock, err := postgres.Querier(ctx, p.pool).Query(ctx, reorderWarehousesSQL, q.TenantID, q.CompanyID, items, branches, keys)
	if err != nil {
		return nil, fmt.Errorf("list low items per warehouse: %w", err)
	}
	defer stock.Close()
	for stock.Next() {
		var key string
		var w plugincaps.ReorderWarehouse
		if err := stock.Scan(&key, &w.WarehouseID, &w.OnHand, &w.Available, &w.Incoming, &w.Threshold, &w.MaxStock); err != nil {
			return nil, fmt.Errorf("list low items per warehouse: %w", err)
		}
		if i, ok := at[key]; ok {
			at := types.StockKey{ProductID: out[i].ProductID, VariantID: out[i].VariantID, WarehouseID: w.WarehouseID}
			if answers[at].HeldBack {
				w.HeldBack, w.Threshold = true, answers[at].Level
			}
			if w.Low() {
				advice := answers.Advice(ctx, at)
				w.SuggestedQuantity, w.Priority = advice.SuggestedQuantity, advice.Priority
			}
			out[i].Warehouses = append(out[i].Warehouses, w)
		}
	}
	if err := stock.Err(); err != nil {
		return nil, fmt.Errorf("list low items per warehouse: %w", err)
	}
	return out, nil
}

// branchesOf are the only warehouses q looks at, nil for every one.
func branchesOf(q plugincaps.ReorderQuery) []string {
	if !q.Restricted {
		return nil
	}
	return append([]string{}, q.WarehouseIDs...)
}

func (p *reorderPort) ReorderAdvice(ctx context.Context, q plugincaps.ReorderQuery, items []plugincaps.StockedItem) ([]plugincaps.ReorderAdvice, error) {
	if p == nil || p.pool == nil {
		return nil, nil
	}
	return service.ReorderAdvice(ctx, postgres.Querier(ctx, p.pool), q.TenantID, q.CompanyID, items, branchesOf(q))
}
