package repository

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type postgresRepository struct {
	postgres.RepoBase
}

func NewRepository(pool db.Pool) *postgresRepository {
	return &postgresRepository{RepoBase: postgres.RepoBase{Pool: pool}}
}

// scopedReturns opens a query with scoped_returns, the company's returns ($1
// tenant, $2 company) the caller's roles reach.
func scopedReturns(ctx context.Context, args []any) (string, []any) {
	q, args := postgres.AppendRecordScopeFilters(`
		WITH scoped_returns AS (
			SELECT * FROM returns
			WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL`,
		args, "Return", authcore.RoleRecordFilters(ctx, "Return", nil))
	return q + ")", args
}

// AggregateReturnMetrics returns scoped return KPI counts/totals in one SQL pass.
func (r *postgresRepository) AggregateReturnMetrics(
	ctx context.Context,
	tenantID, companyID string,
) (*returnstypes.ReturnMetricsSnapshot, error) {
	ctx = r.ReadCtx(ctx)
	out := &returnstypes.ReturnMetricsSnapshot{}
	q, args := scopedReturns(ctx, []any{tenantID, companyID})
	err := r.Querier(ctx).QueryRow(ctx, q+`,
		currency_totals AS (
			SELECT
				COALESCE(
					NULLIF(UPPER(TRIM(ret.raw_payload->>'currency')), ''),
					NULLIF(UPPER(TRIM(s.currency)), ''),
					NULLIF(UPPER(TRIM(c.currency)), '')
				) AS currency,
				COUNT(*) AS count,
				SUM(COALESCE(ret.total, 0)) AS amount
			FROM scoped_returns ret
			LEFT JOIN sales s ON s.id = ret.sale_id AND s.tenant_id = ret.tenant_id AND s.company_id = ret.company_id
			LEFT JOIN companies c ON c.id = ret.company_id AND c.tenant_id = ret.tenant_id
			WHERE ret.voided_at IS NULL AND ret.voided IS DISTINCT FROM true
			GROUP BY 1
		)
		SELECT
			COALESCE(SUM(count), 0)::bigint,
			COALESCE(SUM(amount), 0),
			COALESCE(jsonb_object_agg(currency, amount) FILTER (WHERE currency IS NOT NULL), '{}'::jsonb)
		FROM currency_totals
	`, args...).Scan(
		&out.TotalCount,
		&out.TotalAmount,
		&out.AmountsByCurrency,
	)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AggregateReturnWindow totals the standing returns recorded since a moment,
// by how they were paid back, largest first.
func (r *postgresRepository) AggregateReturnWindow(
	ctx context.Context,
	tenantID, companyID string,
	since time.Time,
) (*returnstypes.ReturnWindowMetrics, error) {
	ctx = r.ReadCtx(ctx)
	q, args := scopedReturns(ctx, []any{tenantID, companyID, since})
	rows, err := r.Querier(ctx).Query(ctx, q+`
		SELECT
			COALESCE(NULLIF(LOWER(TRIM(payment_method_refunded)), ''), 'other') AS method,
			COUNT(*)::bigint,
			COALESCE(SUM(total), 0)::float8,
			COALESCE(SUM(restocking_fee), 0)::float8
		FROM scoped_returns
		WHERE voided_at IS NULL AND voided IS DISTINCT FROM true
		  AND created_at >= $3
		GROUP BY 1
		ORDER BY 3 DESC, 1
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &returnstypes.ReturnWindowMetrics{ByMethod: []returnstypes.ReturnMethodTotal{}}
	for rows.Next() {
		var row returnstypes.ReturnMethodTotal
		var fees float64
		if err := rows.Scan(&row.Method, &row.Count, &row.Amount, &fees); err != nil {
			return nil, err
		}
		out.Count += row.Count
		out.Refunded += row.Amount
		out.RestockingFees += fees
		out.ByMethod = append(out.ByMethod, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
