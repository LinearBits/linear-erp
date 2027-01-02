package repository

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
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
	q, args := postgres.AppendRoleRecordScopeFilters(ctx, `
		WITH scoped_returns AS (
			SELECT * FROM returns
			WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL`,
		args, "Return")
	return q + ")", args
}

const returnCurrency = `COALESCE(
					NULLIF(UPPER(TRIM(ret.raw_payload->>'currency')), ''),
					NULLIF(UPPER(TRIM(s.currency)), ''),
					NULLIF(UPPER(TRIM(c.currency)), '')
				)`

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
				`+returnCurrency+` AS currency,
				COUNT(*) AS count,
				SUM(COALESCE(ret.total, 0)) AS amount
			FROM scoped_returns ret
			LEFT JOIN sales s ON s.id = ret.sale_id AND s.tenant_id = ret.tenant_id AND s.company_id = ret.company_id AND s.deleted_at IS NULL
			LEFT JOIN companies c ON c.id = ret.company_id AND c.tenant_id = ret.tenant_id AND c.deleted_at IS NULL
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

// AggregateReturnWindow groups each method by currency and keeps the original
// all-method response for callers that predate the currency breakdown.
func (r *postgresRepository) AggregateReturnWindow(
	ctx context.Context,
	tenantID, companyID string,
	since time.Time,
) (*returnstypes.ReturnWindowMetrics, error) {
	ctx = r.ReadCtx(ctx)
	q, args := scopedReturns(ctx, []any{tenantID, companyID, since})
	rows, err := r.Querier(ctx).Query(ctx, q+`,
		window_rows AS (
			SELECT COALESCE(`+returnCurrency+`, '') AS currency,
				COALESCE(NULLIF(LOWER(TRIM(ret.payment_method_refunded)), ''), 'other') AS method,
				ret.total, ret.restocking_fee,
				ret.voided_at IS NULL AND ret.voided IS DISTINCT FROM true AS standing
			FROM scoped_returns ret
			LEFT JOIN sales s ON s.id = ret.sale_id AND s.tenant_id = ret.tenant_id AND s.company_id = ret.company_id AND s.deleted_at IS NULL
			LEFT JOIN companies c ON c.id = ret.company_id AND c.tenant_id = ret.tenant_id AND c.deleted_at IS NULL
			WHERE ret.created_at >= $3
		)
		SELECT
			currency, method,
			COUNT(*) FILTER (WHERE standing),
			COALESCE(SUM(total) FILTER (WHERE standing), 0)::float8,
			COALESCE(SUM(restocking_fee) FILTER (WHERE standing), 0)::float8,
			COUNT(*) FILTER (WHERE NOT standing)
		FROM window_rows
		GROUP BY GROUPING SETS ((method), (currency, method))
		ORDER BY currency NULLS FIRST, 4 DESC, method
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &returnstypes.ReturnWindowMetrics{
		ByMethod:   []returnstypes.ReturnMethodTotal{},
		ByCurrency: []returnstypes.ReturnCurrencyTotal{},
	}
	for rows.Next() {
		var row returnstypes.ReturnMethodTotal
		var currency *string
		var fees float64
		var voided int64
		if err := rows.Scan(&currency, &row.Method, &row.Count, &row.Amount, &fees, &voided); err != nil {
			return nil, err
		}
		addWindowRow(out, currency, row, fees, voided)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GROUPING SETS returns a NULL currency for the legacy totals and a separate
// row per currency, including an empty code when the sale has none.
func addWindowRow(
	out *returnstypes.ReturnWindowMetrics,
	currency *string,
	row returnstypes.ReturnMethodTotal,
	fees float64,
	voided int64,
) {
	if currency == nil {
		out.Voided += voided
		if row.Count > 0 {
			out.Count += row.Count
			out.Refunded += row.Amount
			out.RestockingFees += fees
			out.ByMethod = append(out.ByMethod, row)
		}
		return
	}
	if row.Count == 0 {
		return
	}
	n := len(out.ByCurrency)
	if n == 0 || out.ByCurrency[n-1].Currency != *currency {
		out.ByCurrency = append(out.ByCurrency, returnstypes.ReturnCurrencyTotal{Currency: *currency})
		n++
	}
	group := &out.ByCurrency[n-1]
	group.Count += row.Count
	group.Refunded += row.Amount
	group.RestockingFees += fees
	group.ByMethod = append(group.ByMethod, row)
}
