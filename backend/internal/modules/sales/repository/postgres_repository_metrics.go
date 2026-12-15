package repository

import (
	"context"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
)

// AggregateSalesOrderMetrics returns scoped sales-order KPI counts/totals in one SQL pass.
func (r *PostgresRepository) AggregateSalesOrderMetrics(
	ctx context.Context,
	tenantID, companyID string,
) (*salestypes.DocumentListMetricsSnapshot, error) {
	ctx = r.ReadCtx(ctx)
	out := &salestypes.DocumentListMetricsSnapshot{}
	var amountsByCurrency []byte
	q, args := postgres.AppendRecordScopeFilters(`
		WITH currency_totals AS (
		SELECT
		  COALESCE(NULLIF(UPPER(raw_payload->>'currency'), ''),
		    (SELECT currency FROM companies WHERE tenant_id = $1 AND id = $2), 'EGP') AS currency,
		  COUNT(*) AS total_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('confirmed', 'processing')
		  ) AS positive_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('pending', 'pending_approval')
		  ) AS pending_count,
		  COALESCE(SUM(COALESCE(total, 0)) FILTER (
		    WHERE LOWER(COALESCE(status, '')) NOT IN ('cancelled')
		  ), 0) AS total_amount
		FROM sales_orders
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
	`, []any{tenantID, companyID}, "SalesOrder", authcore.ApplyDataScopeToFilters(ctx, "SalesOrder", nil))
	q += `
		GROUP BY 1
		)
		SELECT COALESCE(SUM(total_count), 0), COALESCE(SUM(positive_count), 0),
		  COALESCE(SUM(pending_count), 0), COALESCE(SUM(total_amount), 0),
		  COALESCE(jsonb_object_agg(currency, total_amount), '{}'::jsonb)
		FROM currency_totals
	`
	err := r.Querier(ctx).QueryRow(ctx, q, args...).Scan(
		&out.TotalCount,
		&out.PositiveCount,
		&out.PendingCount,
		&out.TotalAmount,
		&amountsByCurrency,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(amountsByCurrency, &out.AmountsByCurrency); err != nil {
		return nil, err
	}
	return out, nil
}

// AggregateQuotationMetrics returns scoped quotation KPI counts/totals in one SQL pass.
func (r *PostgresRepository) AggregateQuotationMetrics(
	ctx context.Context,
	tenantID, companyID string,
) (*salestypes.DocumentListMetricsSnapshot, error) {
	ctx = r.ReadCtx(ctx)
	out := &salestypes.DocumentListMetricsSnapshot{}
	var amountsByCurrency []byte
	// A quotation keeps its currency in its own column.
	q, args := postgres.AppendRecordScopeFilters(`
		WITH currency_totals AS (
		SELECT
		  COALESCE(NULLIF(UPPER(BTRIM(currency)), ''), NULLIF(UPPER(raw_payload->>'currency'), ''),
		    (SELECT currency FROM companies WHERE tenant_id = $1 AND id = $2), 'EGP') AS currency,
		  COUNT(*) AS total_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('accepted', 'converted')
		  ) AS positive_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('draft', 'sent')
		  ) AS pending_count,
		  COALESCE(SUM(COALESCE(total, 0)) FILTER (
		    WHERE LOWER(COALESCE(status, '')) NOT IN ('cancelled', 'rejected', 'expired')
		  ), 0) AS total_amount
		FROM quotations
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
	`, []any{tenantID, companyID}, "Quotation", authcore.ApplyDataScopeToFilters(ctx, "Quotation", nil))
	q += `
		GROUP BY 1
		)
		SELECT COALESCE(SUM(total_count), 0), COALESCE(SUM(positive_count), 0),
		  COALESCE(SUM(pending_count), 0), COALESCE(SUM(total_amount), 0),
		  COALESCE(jsonb_object_agg(currency, total_amount), '{}'::jsonb)
		FROM currency_totals
	`
	err := r.Querier(ctx).QueryRow(ctx, q, args...).Scan(
		&out.TotalCount,
		&out.PositiveCount,
		&out.PendingCount,
		&out.TotalAmount,
		&amountsByCurrency,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(amountsByCurrency, &out.AmountsByCurrency); err != nil {
		return nil, err
	}
	return out, nil
}

// ProductSoldQuantity is what the company sold of a product on the sales that
// count (completed, partially refunded, refunded) less what customers
// returned, and the number of those sales. A voided or pending sale sold
// nothing.
func (r *PostgresRepository) ProductSoldQuantity(ctx context.Context, tenantID, companyID, productID string) (float64, int64, error) {
	ctx = r.ReadCtx(ctx)
	const q = `
		SELECT COALESCE(SUM(x.quantity), 0)::float8, COUNT(DISTINCT x.sale_id) FILTER (WHERE x.sold)
		FROM (
		  SELECT si.sale_id, COALESCE(si.quantity, 0) AS quantity, true AS sold
		  FROM sale_items si
		  JOIN sales s ON s.id = si.sale_id AND s.tenant_id = si.tenant_id
		  WHERE si.tenant_id = $1 AND si.company_id = $2 AND si.product_id = $3 AND si.deleted_at IS NULL
		    AND s.deleted_at IS NULL
		    AND LOWER(COALESCE(s.status, '')) IN ('completed', 'partially_refunded', 'refunded')
		  UNION ALL
		  SELECT ret.sale_id, -COALESCE((li->>'quantity_returned')::numeric, 0), false
		  FROM returns ret
		  CROSS JOIN LATERAL jsonb_array_elements(
		    CASE WHEN jsonb_typeof(ret.items) = 'array' THEN ret.items ELSE '[]'::jsonb END) li
		  WHERE ret.tenant_id = $1 AND ret.company_id = $2 AND ret.deleted_at IS NULL
		    AND LOWER(COALESCE(ret.status, '')) = 'completed' AND li->>'product_id' = $3
		) x`
	var quantity float64
	var sales int64
	if err := r.Querier(ctx).QueryRow(ctx, q, tenantID, companyID, productID).Scan(&quantity, &sales); err != nil {
		return 0, 0, err
	}
	return quantity, sales, nil
}
