package stockfacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const productPartsSQL = `
	SELECT p.id, COALESCE(c.product_variant_id, ''), p.name, COALESCE(NULLIF(v.name, ''), p.name),
		LOWER(COALESCE(p.product_type, '')) = 'bundle', COALESCE(p.unit_of_measure, ''),
		COALESCE(c.component_product_id, ''), COALESCE(c.component_variant_id, ''), COALESCE(c.quantity, 0)::float8,
		COALESCE(NULLIF(cv.name, ''), cp.name, ''),
		COALESCE(cp.track_serial_numbers, false) OR COALESCE(cv.track_serial_numbers, false),
		COALESCE(cp.track_batches, false) OR COALESCE(cv.track_batches, false),
		cp.deleted_at IS NOT NULL OR cv.deleted_at IS NOT NULL,
		COALESCE(cp.archived, false) OR COALESCE(cv.archived, false),
		COALESCE(cp.track_inventory, false)
			AND LOWER(COALESCE(cp.product_type, '')) NOT IN ('service', 'non_inventory', 'non-inventory', 'digital', 'bundle'),
		c.component_variant_id IS NULL AND EXISTS (SELECT 1 FROM product_variants v2
			WHERE v2.product_id = cp.id AND v2.deleted_at IS NULL AND v2.is_active AND NOT v2.archived)
	FROM products p
	LEFT JOIN product_components c ON c.product_id = p.id AND c.tenant_id = p.tenant_id AND c.company_id = p.company_id
	LEFT JOIN product_variants v ON v.id = c.product_variant_id
	LEFT JOIN products cp ON cp.id = c.component_product_id AND cp.tenant_id = p.tenant_id
	LEFT JOIN product_variants cv ON cv.id = c.component_variant_id
	WHERE p.tenant_id::text = $1 AND p.company_id = $2 AND p.id = ANY($3)
		AND (c.id IS NOT NULL OR LOWER(COALESCE(p.product_type, '')) = 'bundle')
	ORDER BY p.id, c.product_variant_id NULLS FIRST, c.sort_order, c.id`

// ProductParts implements plugincaps.CatalogStockFactsPort.
func (p *Port) ProductParts(ctx context.Context, tenantID, companyID string, productIDs []string) (plugincaps.ProductPartLists, error) {
	out := plugincaps.ProductPartLists{}
	if len(productIDs) == 0 {
		return out, nil
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, productPartsSQL, tenantID, companyID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("load product parts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key plugincaps.TrackingKey
		var productName string
		var list plugincaps.ProductParts
		var part plugincaps.ProductPart
		var deleted, archived, stocked, styled bool
		if err := rows.Scan(&key.ProductID, &key.VariantID, &productName, &list.Name, &list.Bundle, &list.Unit,
			&part.ProductID, &part.VariantID, &part.Quantity, &part.Name,
			&part.Tracking.Serial, &part.Tracking.Batch, &deleted, &archived, &stocked, &styled); err != nil {
			return nil, fmt.Errorf("load product parts: %w", err)
		}
		product := plugincaps.TrackingKey{ProductID: key.ProductID}
		if _, known := out[product]; !known && list.Bundle {
			out[product] = plugincaps.ProductParts{Name: productName, Bundle: true, Unit: list.Unit}
		}
		if part.ProductID == "" {
			continue
		}
		switch {
		case deleted:
			part.Unusable = "was deleted"
		case archived:
			part.Unusable = "is archived"
		case !stocked:
			part.Unusable = "is not kept in stock"
		case styled:
			part.Unusable = "comes in sizes or colours now: choose which one"
		}
		list.Parts = append(out[key].Parts, part)
		out[key] = list
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load product parts: %w", err)
	}
	return out, nil
}

const madeAheadItemsSQL = `
	SELECT p.id, COALESCE(v.id, ''), COALESCE(NULLIF(v.name, ''), p.name), COALESCE(p.unit_of_measure, '')
	FROM products p
	LEFT JOIN product_variants v ON v.product_id = p.id AND v.tenant_id = p.tenant_id
		AND v.deleted_at IS NULL AND v.is_active AND NOT v.archived
	WHERE p.tenant_id::text = $1 AND p.company_id = $2 AND p.deleted_at IS NULL
		AND p.is_active AND NOT p.archived AND p.track_inventory
		AND LOWER(COALESCE(p.product_type, '')) NOT IN ('service', 'non_inventory', 'non-inventory', 'digital', 'bundle')
		AND EXISTS (SELECT 1 FROM product_components c
			WHERE c.tenant_id = p.tenant_id AND c.company_id = p.company_id AND c.product_id = p.id
				AND (c.product_variant_id IS NULL OR c.product_variant_id = v.id))
		AND ($3 = '' OR strpos(LOWER(p.name || ' ' || COALESCE(v.name, '')), LOWER($3)) > 0)
	ORDER BY 3, 1, 2
	LIMIT $4`

// MadeAheadItems implements plugincaps.CatalogStockFactsPort.
func (p *Port) MadeAheadItems(ctx context.Context, tenantID, companyID, search string, limit int) ([]plugincaps.MadeAheadItem, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, madeAheadItemsSQL, tenantID, companyID, search, limit)
	if err != nil {
		return nil, fmt.Errorf("list made ahead items: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[plugincaps.MadeAheadItem])
	if err != nil {
		return nil, fmt.Errorf("list made ahead items: %w", err)
	}
	return items, nil
}
