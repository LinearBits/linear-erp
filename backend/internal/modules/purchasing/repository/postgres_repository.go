package repository

import (
	"context"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type postgresRepository struct {
	postgres.RepoBase
}

func NewRepository(pool db.Pool) types.Repository {
	return &postgresRepository{RepoBase: postgres.RepoBase{Pool: pool}}
}

// AggregatePurchaseOrderMetrics returns scoped PO KPI counts/totals in one SQL pass
// (mirrors finance AggregateFinanceMetrics open-PO sum style).
func (r *postgresRepository) AggregatePurchaseOrderMetrics(
	ctx context.Context,
	tenantID, companyID string,
) (*types.PurchaseOrderMetricsSnapshot, error) {
	ctx = r.ReadCtx(ctx)
	out := &types.PurchaseOrderMetricsSnapshot{}
	var amountsByCurrency []byte
	err := r.Querier(ctx).QueryRow(ctx, `
		WITH currency_totals AS (
		SELECT
		  COALESCE(NULLIF(UPPER(currency), ''),
		    (SELECT currency FROM companies WHERE tenant_id = $1 AND id = $2), 'EGP') AS currency,
		  COUNT(*) AS total_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('approved', 'sent', 'partially_received', 'received', 'closed')
		  ) AS approved_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('draft', 'submitted')
		  ) AS pending_count,
		  -- Committed spend: what approval bound the company to; drafts and
		  -- orders still waiting on approval are not commitments yet.
		  COALESCE(SUM(COALESCE(total, 0)) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('approved', 'sent', 'partially_received', 'received', 'closed')
		  ), 0) AS total_amount
		FROM purchase_orders
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		GROUP BY 1
		)
		SELECT COALESCE(SUM(total_count), 0), COALESCE(SUM(approved_count), 0),
		  COALESCE(SUM(pending_count), 0), COALESCE(SUM(total_amount), 0),
		  COALESCE(jsonb_object_agg(currency, total_amount), '{}'::jsonb)
		FROM currency_totals
	`, tenantID, companyID).Scan(
		&out.TotalCount,
		&out.ApprovedCount,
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
