// Package stockfacts serves the product facts the supply suite's stock rules
// and reports read (plugincaps.CatalogStockFactsPort): serial and batch
// tracking, styles stocked per variant, the product census of the inventory
// hub, product labels for reports, and the sellable stock items with their
// reorder thresholds that inventory's low-stock rule checks.
package stockfacts

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Port implements catalog.stock_facts over the products, product_variants
// and categories tables. Every statement runs in the transaction ctx
// carries, if any.
type Port struct {
	pool db.Pool
}

// New returns the stock facts port over pool.
func New(pool db.Pool) *Port {
	return &Port{pool: pool}
}

var _ plugincaps.CatalogStockFactsPort = (*Port)(nil)

// ProductTrackingQuery loads the name and serial/batch flags for a batch of product/variant
// keys in one statement.
const ProductTrackingQuery = `
	SELECT k.product_id, k.variant_id,
		COALESCE(p.track_serial_numbers, false) OR COALESCE(v.track_serial_numbers, false),
		COALESCE(p.track_batches, false) OR COALESCE(v.track_batches, false),
		COALESCE(p.name, '')
	FROM unnest($3::text[], $4::text[]) AS k(product_id, variant_id)
	JOIN products p ON p.id = k.product_id AND p.tenant_id::text = $1 AND p.company_id = $2
	LEFT JOIN product_variants v ON v.id = NULLIF(k.variant_id, '') AND v.product_id = p.id`

// ProductTracking implements plugincaps.CatalogStockFactsPort.
func (p *Port) ProductTracking(ctx context.Context, tenantID, companyID string, keys []plugincaps.TrackingKey) (map[plugincaps.TrackingKey]plugincaps.TrackingFlags, error) {
	out := make(map[plugincaps.TrackingKey]plugincaps.TrackingFlags, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	productIDs := make([]string, 0, len(keys))
	variantIDs := make([]string, 0, len(keys))
	seen := map[plugincaps.TrackingKey]bool{}
	for _, k := range keys {
		if seen[k] {
			continue
		}
		seen[k] = true
		productIDs = append(productIDs, k.ProductID)
		variantIDs = append(variantIDs, k.VariantID)
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, ProductTrackingQuery, tenantID, companyID, productIDs, variantIDs)
	if err != nil {
		return nil, fmt.Errorf("load product tracking: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k plugincaps.TrackingKey
		var t plugincaps.TrackingFlags
		if err := rows.Scan(&k.ProductID, &k.VariantID, &t.Serial, &t.Batch, &t.Name); err != nil {
			return nil, fmt.Errorf("load product tracking: %w", err)
		}
		out[k] = t
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load product tracking: %w", err)
	}
	return out, nil
}

// StyleWithVariants implements plugincaps.CatalogStockFactsPort.
func (p *Port) StyleWithVariants(ctx context.Context, tenantID string, productIDs []string) (string, bool, error) {
	if len(productIDs) == 0 {
		return "", false, nil
	}
	var name string
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `
		SELECT COALESCE(p.name, v.product_id)
		FROM product_variants v
		LEFT JOIN products p ON p.id = v.product_id AND p.tenant_id = v.tenant_id
		WHERE v.tenant_id = $1 AND v.product_id = ANY($2)
			AND v.deleted_at IS NULL AND v.is_active AND NOT v.archived
		LIMIT 1`, tenantID, productIDs).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return name, true, nil
}

// ProductCensus implements plugincaps.CatalogStockFactsPort.
func (p *Port) ProductCensus(ctx context.Context, tenantID, companyID string) (plugincaps.ProductCensus, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT id, track_inventory IS TRUE
		FROM products
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL AND NOT archived
		ORDER BY id`, tenantID, companyID)
	if err != nil {
		return plugincaps.ProductCensus{}, fmt.Errorf("count products: %w", err)
	}
	defer rows.Close()
	census := plugincaps.ProductCensus{TrackedIDs: []string{}}
	for rows.Next() {
		var id string
		var tracked bool
		if err := rows.Scan(&id, &tracked); err != nil {
			return plugincaps.ProductCensus{}, fmt.Errorf("count products: %w", err)
		}
		census.Total++
		if tracked {
			census.TrackedIDs = append(census.TrackedIDs, id)
		}
	}
	if err := rows.Err(); err != nil {
		return plugincaps.ProductCensus{}, fmt.Errorf("count products: %w", err)
	}
	return census, nil
}

// ProductLabels implements plugincaps.CatalogStockFactsPort.
func (p *Port) ProductLabels(ctx context.Context, tenantID string, productIDs []string) (map[string]plugincaps.ProductLabel, error) {
	out := make(map[string]plugincaps.ProductLabel, len(productIDs))
	if len(productIDs) == 0 {
		return out, nil
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT p.id, COALESCE(p.name, ''), COALESCE(p.sku, ''), COALESCE(c.name, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id AND c.tenant_id = p.tenant_id
		WHERE p.tenant_id = $1 AND p.id = ANY($2)`, tenantID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("label products: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var l plugincaps.ProductLabel
		if err := rows.Scan(&id, &l.Name, &l.SKU, &l.Category); err != nil {
			return nil, fmt.Errorf("label products: %w", err)
		}
		out[id] = l
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("label products: %w", err)
	}
	return out, nil
}
