package stockfacts

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// StockedItemsQuery lists the company's sellable stock items: each active
// variant, or the product itself when it has no active variants, of a live,
// active product that tracks inventory. An item's own threshold is the
// variant's reorder level or minimum stock level, then its product's; "0"
// when it has none. The numeric goes out as text without trailing zeros
// ("2.5", not "2.5000"), so inventory reads it back exactly. The buying terms
// that follow are figures for inventory's reorder rule.
const StockedItemsQuery = `
	WITH stocked AS (
		SELECT p.id, p.tenant_id, p.name, p.sku, p.reorder_level, p.min_stock_level,
			p.reorder_quantity, p.max_stock_level, p.cost_price, p.lead_time_days FROM products p
		WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.deleted_at IS NULL
			AND p.is_active AND NOT p.archived AND p.track_inventory
			AND LOWER(COALESCE(p.product_type, '')) NOT IN ('service', 'non_inventory', 'non-inventory', 'digital', 'bundle')
	)
	SELECT p.id, '', p.name, '', COALESCE(p.sku, ''),
		trim_scale(COALESCE(NULLIF(p.reorder_level, 0), NULLIF(p.min_stock_level, 0), 0))::text,
		GREATEST(COALESCE(p.reorder_quantity, 0), 0)::float8, GREATEST(COALESCE(p.max_stock_level, 0), 0)::float8,
		GREATEST(COALESCE(p.cost_price, 0), 0)::float8, GREATEST(COALESCE(p.lead_time_days, 0), 0)
	FROM stocked p
	WHERE NOT EXISTS (
		SELECT 1 FROM product_variants v
		WHERE v.product_id = p.id AND v.tenant_id = p.tenant_id
			AND v.deleted_at IS NULL AND v.is_active AND NOT v.archived
	)
	UNION ALL
	SELECT p.id, v.id, p.name, v.name, COALESCE(NULLIF(v.sku, ''), p.sku, ''),
		trim_scale(COALESCE(NULLIF(v.reorder_level, 0), NULLIF(v.min_stock_level, 0),
			NULLIF(p.reorder_level, 0), NULLIF(p.min_stock_level, 0), 0))::text,
		GREATEST(COALESCE(NULLIF(v.reorder_quantity, 0), p.reorder_quantity, 0), 0)::float8, GREATEST(COALESCE(p.max_stock_level, 0), 0)::float8,
		GREATEST(COALESCE(NULLIF(v.cost_price, 0), p.cost_price, 0), 0)::float8, GREATEST(COALESCE(p.lead_time_days, 0), 0)
	FROM stocked p
	JOIN product_variants v ON v.product_id = p.id AND v.tenant_id = p.tenant_id
		AND v.deleted_at IS NULL AND v.is_active AND NOT v.archived`

// StockedItems implements plugincaps.CatalogStockFactsPort.
func (p *Port) StockedItems(ctx context.Context, tenantID, companyID string) ([]plugincaps.StockedItem, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, StockedItemsQuery, tenantID, companyID)
	if err != nil {
		return nil, fmt.Errorf("list stocked items: %w", err)
	}
	defer rows.Close()
	out := []plugincaps.StockedItem{}
	for rows.Next() {
		var it plugincaps.StockedItem
		if err := rows.Scan(&it.ProductID, &it.VariantID, &it.Name, &it.VariantName, &it.SKU, &it.Threshold,
			&it.ReorderQuantity, &it.MaxStockLevel, &it.UnitCost, &it.LeadTimeDays); err != nil {
			return nil, fmt.Errorf("list stocked items: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list stocked items: %w", err)
	}
	return out, nil
}
