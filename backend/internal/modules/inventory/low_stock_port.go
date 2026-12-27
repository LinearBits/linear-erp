package inventory

import (
	"context"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// lowStockSampleSQL counts the company's products with a sellable item at or
// below its reorder threshold (productfields.LowStockProductsCTE, catalog's
// items in $6; the low stock page and the inventory hub count the same) and
// returns the $3 lowest, each with its lowest item. $5 false limits them to
// the products in $4.
var lowStockSampleSQL = productfields.LowStockProductsCTE(6) + `
	SELECT COUNT(*) OVER (), json_build_object(
		'id', p.product_id, 'variant_id', p.variant_id, 'name', p.name, 'variant_name', p.variant_name,
		'sku', p.sku, 'stock_quantity', p.on_hand, 'threshold', p.threshold, 'low_items', p.low_items,
		'warehouse_name', (SELECT w.name FROM warehouses w WHERE w.id = p.warehouse_id AND w.tenant_id = $1))
	FROM low_products p
	WHERE $5::bool OR p.product_id = ANY($4::text[])
	ORDER BY p.on_hand ASC, p.name ASC, p.product_id ASC
	LIMIT $3`

// NewLowStockPort returns the inventory.low_stock capability over pool, on
// the sellable items catalog lists (catalog.stock_facts).
func NewLowStockPort(pool db.Pool, catalog service.StockFactsSource) plugincaps.InventoryLowStockPort {
	return &lowStockPort{pool: pool, catalog: catalog}
}

type lowStockPort struct {
	pool    db.Pool
	catalog service.StockFactsSource
}

func (p *lowStockPort) LowStockCountAndSample(ctx context.Context, q plugincaps.LowStockQuery) (int64, []map[string]any, error) {
	sample := make([]map[string]any, 0)
	if p == nil || p.pool == nil || (q.Restricted && len(q.ProductIDs) == 0) {
		return 0, sample, nil
	}
	limit := q.SampleLimit
	if limit <= 0 {
		limit = 10
	}
	productIDs := q.ProductIDs
	if productIDs == nil {
		productIDs = []string{}
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	// Catalog lists the sellable items; without catalog there are none, so
	// nothing is low.
	stocked, err := service.StockedItems(ctx, p.catalog, q.TenantID, q.CompanyID)
	if err != nil {
		return 0, nil, logging.LogInfraErrorAndReturn(ctx, "inventory.low_stock.stocked_items_failed", "inventory.lowStockPort.LowStockCountAndSample", "stocked_items", err)
	}
	if len(stocked) == 0 {
		return 0, sample, nil
	}
	items, _, err := service.RuledItemsParam(ctx, postgres.Querier(ctx, p.pool), q.TenantID, q.CompanyID, stocked, nil)
	if err != nil {
		return 0, nil, logging.LogInfraErrorAndReturn(ctx, "inventory.low_stock.ruled_items_failed", "inventory.lowStockPort.LowStockCountAndSample", "ruled_items", err)
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, lowStockSampleSQL, q.TenantID, q.CompanyID, limit, productIDs, !q.Restricted, items)
	if err != nil {
		return 0, nil, logging.LogInfraErrorAndReturn(ctx, "inventory.low_stock.query_failed", "inventory.lowStockPort.LowStockCountAndSample", "query", err)
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&total, &raw); err != nil {
			return total, sample, logging.LogInfraErrorAndReturn(ctx, "inventory.low_stock.scan_failed", "inventory.lowStockPort.LowStockCountAndSample", "scan", err)
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return total, sample, logging.LogInfraErrorAndReturn(ctx, "inventory.low_stock.unmarshal_failed", "inventory.lowStockPort.LowStockCountAndSample", "unmarshal", err)
		}
		sample = append(sample, row)
	}
	if err := rows.Err(); err != nil {
		return total, sample, logging.LogInfraErrorAndReturn(ctx, "inventory.low_stock.rows_err", "inventory.lowStockPort.LowStockCountAndSample", "rows_err", err)
	}
	return total, sample, nil
}
