package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// CostCenterRepository reads a company's cost centers, what is booked to them
// by default, and what the ledger holds for each.
type CostCenterRepository interface {
	// CostCenters are the company's cost centers. A deleted one is among them,
	// inactive, because posted lines still name it.
	CostCenters(ctx context.Context, tenantID, companyID string) ([]types.CostCenter, error)
	// CostCenterDefaults are the warehouses and tills booked to a cost center.
	CostCenterDefaults(ctx context.Context, tenantID, companyID string) ([]types.CostCenterDefault, error)
	// SetCostCenterDefault books a warehouse or a till to its cost center, or
	// to none when it names none.
	SetCostCenterDefault(ctx context.Context, tenantID, companyID string, to types.CostCenterDefault, userID string) error
	// AggregateLedgersByCostCenter is AggregateLedgers split by cost center
	// ("" is unassigned): per account it adds up to what that returns.
	AggregateLedgersByCostCenter(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]types.CostCenterLedgerRow, error)
}

func (r *PostgresRepository) CostCenters(ctx context.Context, tenantID, companyID string) ([]types.CostCenter, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT id, COALESCE(code, ''), COALESCE(name, ''), kind, COALESCE(parent_id, ''),
			COALESCE(status, 'active') = 'active' AND NOT archived AND deleted_at IS NULL
		FROM cost_centers
		WHERE tenant_id = $1::uuid AND company_id = $2
		ORDER BY lower(btrim(code)), id`, tenantID, companyID)
	if err != nil {
		return nil, fmt.Errorf("list cost centers: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[types.CostCenter])
}

func (r *PostgresRepository) CostCenterDefaults(ctx context.Context, tenantID, companyID string) ([]types.CostCenterDefault, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT source_type, source_id, cost_center_id
		FROM cost_center_defaults
		WHERE tenant_id = $1::uuid AND company_id = $2
		ORDER BY source_type, source_id`, tenantID, companyID)
	if err != nil {
		return nil, fmt.Errorf("list cost center defaults: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[types.CostCenterDefault])
}

func (r *PostgresRepository) SetCostCenterDefault(ctx context.Context, tenantID, companyID string, to types.CostCenterDefault, userID string) error {
	return postgres.RunInTx(ctx, r.Pool, func(tx pgx.Tx) error {
		if to.CostCenterID == "" {
			if _, err := tx.Exec(ctx, `
				DELETE FROM cost_center_defaults
				WHERE tenant_id = $1::uuid AND company_id = $2 AND source_type = $3 AND source_id = $4`,
				tenantID, companyID, to.SourceType, to.SourceID); err != nil {
				return fmt.Errorf("clear cost center default: %w", err)
			}
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO cost_center_defaults (tenant_id, company_id, source_type, source_id, cost_center_id, updated_by_id)
			VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, ''))
			ON CONFLICT ON CONSTRAINT cost_center_defaults_source_key DO UPDATE SET
				cost_center_id = EXCLUDED.cost_center_id, updated_by_id = EXCLUDED.updated_by_id, updated_at = now()`,
			tenantID, companyID, to.SourceType, to.SourceID, to.CostCenterID, userID); err != nil {
			return fmt.Errorf("save cost center default: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) AggregateLedgersByCostCenter(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]types.CostCenterLedgerRow, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	dateFilter, args, err := ledgerWindowFilter([]any{tenantID, companyID}, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT COALESCE(tl.cost_center_id, ''), COALESCE(tl.account_id, ''), COALESCE(ca.account_code, ''),
			COALESCE(ca.account_name, ''), lower(COALESCE(ca.account_type, '')), lower(COALESCE(ca.account_subtype, '')),
			COALESCE(SUM(tl.debit), 0)::float8, COALESCE(SUM(tl.credit), 0)::float8
		FROM transaction_ledgers tl`+postedLedgerJoin+`
		LEFT JOIN chart_of_accounts ca ON ca.id = tl.account_id AND ca.tenant_id = tl.tenant_id
		WHERE tl.tenant_id = $1 AND tl.company_id = $2 AND tl.deleted_at IS NULL`+dateFilter+`
		GROUP BY 1, 2, 3, 4, 5, 6`, args...)
	if err != nil {
		return nil, fmt.Errorf("aggregate ledger by cost center: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[types.CostCenterLedgerRow])
}
