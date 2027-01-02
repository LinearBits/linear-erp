package repository

import (
	"context"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// RecordPosProductClick persists a POS product-click activity event.
func (r *PostgresRepository) RecordPosProductClick(
	ctx context.Context,
	tenantID, companyID, userID, productID string,
) error {
	ctx, span := observability.StartSpan(ctx, "db.RecordPosProductClick")
	span.SetAttributes(
		attribute.String("db.entity", "PosUserActivity"),
		attribute.String("db.operation", "RecordPosProductClick"),
	)
	defer span.End()
	_, err := r.Querier(ctx).Exec(ctx,
		`INSERT INTO pos_user_activity (id, tenant_id, company_id, user_id, activity_type, product_id)
		 VALUES ($1, $2, $3, $4, 'click', $5)`,
		uuid.NewString(), tenantID, companyID, userID, productID)
	return err
}

// ListFrequentProducts returns the most-clicked active products as raw JSON maps
// alongside the total distinct clicked-product count, for the POS init payload.
//
// NOTE: reads the catalog `products` table directly — see GetFrequentProducts.
func (r *PostgresRepository) ListFrequentProducts(
	ctx context.Context,
	tenantID, companyID string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	ctx = r.ReadCtx(ctx)
	ctx, span := observability.StartSpan(ctx, "db.ListFrequentProducts")
	span.SetAttributes(
		attribute.String("db.entity", "Product"),
		attribute.String("db.operation", "ListFrequentProducts"),
	)
	defer span.End()

	rows, err := r.Querier(ctx).Query(ctx, frequentProductsSQL, tenantID, companyID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	return postgres.ScanJSONRowsWithTotal[map[string]any](rows)
}

// frequentProductsSQL projects the POS catalog columns (not p.* and not cost_price).
// Like the catalog lookup it lists only what the till can sell: active, not
// archived, and available in POS; the total counts the same products.
const frequentProductsSQL = `
		WITH sellable AS (
			SELECT p.id, p.name, p.sku, p.barcode, p.price AS selling_price, p.images, p.tax_rate, p.tax_category, a.click_count
			FROM products p
			JOIN (
				SELECT product_id, COUNT(*) as click_count
				FROM pos_user_activity
				WHERE tenant_id = $1 AND company_id = $2 AND activity_type = 'click' AND created_at >= NOW() - INTERVAL '30 days'
				GROUP BY product_id
			) a ON p.id = a.product_id
			WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.deleted_at IS NULL AND p.is_active = true
			  AND p.archived = false AND p.available_in_pos = true
		)
		SELECT row_to_json(t), (SELECT COUNT(*) FROM sellable) FROM (
			SELECT id, name, sku, barcode, selling_price, images, tax_rate, tax_category
			FROM sellable
			ORDER BY click_count DESC, id ASC
			LIMIT $3 OFFSET $4
		) t`
