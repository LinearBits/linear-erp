package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type inventoryHubSQLStats struct {
	TotalProducts   int64
	LowStockCount   int64
	OutOfStockCount int64
	// Incomplete is true when SQL could not run (e.g. nil read pool).
	Incomplete bool
}

// queryInventoryHubSQLStats counts the hub figures. products is catalog's
// census of the company's live products (catalog.stock_facts): it gives the
// product total and the products that track inventory, whose stock decides
// which are out of stock. stocked is catalog's sellable stock items with their
// thresholds (catalog.stock_facts StockedItems), the items checked for low
// stock.
func queryInventoryHubSQLStats(
	ctx context.Context,
	pool db.Pool,
	tenantID, companyID, warehouseID string,
	products plugincaps.ProductCensus,
	stocked []plugincaps.StockedItem,
) (inventoryHubSQLStats, error) {
	return queryInventoryHubSQLStatsForBranches(ctx, pool, tenantID, companyID, warehouseID, nil, products, stocked)
}

func queryInventoryHubSQLStatsForBranches(
	ctx context.Context,
	pool db.Pool,
	tenantID, companyID, warehouseID string,
	branches []string,
	products plugincaps.ProductCensus,
	stocked []plugincaps.StockedItem,
) (inventoryHubSQLStats, error) {
	var stats inventoryHubSQLStats
	if pool == nil {
		// Do not fail-open as a successful zero inventory — mark incomplete so
		// callers can surface unavailability (mirrors ValuationIncomplete).
		stats.Incomplete = true
		return stats, nil
	}
	trackedIDs := products.TrackedIDs
	if trackedIDs == nil {
		trackedIDs = []string{}
	}
	items, _, err := RuledItemsParam(ctx, pool, tenantID, companyID, stocked, branches)
	if err != nil {
		return stats, err
	}
	// Archived products are not counted. A service or other product that does
	// not track inventory counts as a product but is never out of stock. Low
	// stock is what the low stock page lists (productfields.LowStockProductsCTE):
	// products with an item at or below its reorder level, out of stock ones
	// included. An item is low on its stock over every warehouse; with a
	// warehouse filter the count keeps the low products that warehouse stocks.
	err = pool.QueryRow(ctx, productfields.LowStockProductsInCTE(6, 7)+`,
		stock AS (
			SELECT
				product_id,
				COALESCE(SUM(quantity_on_hand), 0) AS qty
			FROM stock_levels
			WHERE tenant_id = $1
				AND company_id = $2
				AND deleted_at IS NULL
				AND ($3 = '' OR warehouse_id = $3)
				AND ($7::text[] IS NULL OR warehouse_id = ANY($7::text[]))
			GROUP BY product_id
		),
		tracked_stats AS (
			SELECT t.id, COALESCE(s.qty, 0) AS qty
			FROM unnest($4::text[]) AS t(id)
			LEFT JOIN stock s ON s.product_id = t.id
		)
		SELECT
			$5::bigint,
			(SELECT COUNT(*) FROM low_products p WHERE $3 = '' OR EXISTS (
					SELECT 1 FROM stock_levels sl
					WHERE sl.tenant_id = $1 AND sl.company_id = $2 AND sl.deleted_at IS NULL
						AND sl.warehouse_id = $3
						AND ($7::text[] IS NULL OR sl.warehouse_id = ANY($7::text[]))
						AND sl.product_id = p.product_id))::bigint,
			COUNT(*) FILTER (WHERE qty <= 0)::bigint
		FROM tracked_stats
	`, tenantID, companyID, warehouseID, trackedIDs, products.Total, items, branches).Scan(
		&stats.TotalProducts,
		&stats.LowStockCount,
		&stats.OutOfStockCount,
	)
	return stats, err
}
