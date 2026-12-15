package testutil

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// SeedPayrollFixtures seeds an approved payroll run and payslip for processPayrollRun flow tests.
func SeedPayrollFixtures(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO payroll_runs (
			id, tenant_id, company_id, run_number, status,
			period_start, period_end, total_net, employee_count
		) VALUES (
			$1, $2, $3, 'PR-FLOW-1', 'calculated',
			'2026-06-01', '2026-06-30', 1500.00, 1
		)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			status = EXCLUDED.status,
			total_net = EXCLUDED.total_net`,
		PayrollRunID, tenantID, companyID)
	require.NoError(tb, err, "insert payroll run")

	_, err = db.Exec(ctx, `
		INSERT INTO payslips (
			id, tenant_id, company_id, payroll_run_id, employee_name,
			status, net_pay, gross_pay, tax_amount
		) VALUES (
			$1, $2, $3, $4, 'Flow Employee',
			'draft', 1500.00, 1800.00, 300.00
		)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			payroll_run_id = EXCLUDED.payroll_run_id,
			status = EXCLUDED.status,
			net_pay = EXCLUDED.net_pay,
			gross_pay = EXCLUDED.gross_pay,
			tax_amount = EXCLUDED.tax_amount`,
		PayrollPayslipID, tenantID, companyID, PayrollRunID)
	require.NoError(tb, err, "insert payslip")
}

// SeedLoyaltyFixtures seeds an available reward for redeemReward flow tests,
// and a loyalty account holding one 100-point award as AwardPoints records
// it: the account balance, the customer's read copy and the EARN ledger row.
func SeedLoyaltyFixtures(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO customers (id, tenant_id, company_id, full_name, loyalty_points, total_points_earned, total_points_redeemed)
		VALUES ($1, $2, $3, 'Loyalty Customer', 100, 100, 0)
		ON CONFLICT (id) DO UPDATE SET
			loyalty_points = EXCLUDED.loyalty_points,
			total_points_earned = EXCLUDED.total_points_earned,
			total_points_redeemed = EXCLUDED.total_points_redeemed`, LoyaltyCustomerID, tenantID, companyID)
	require.NoError(tb, err, "insert loyalty customer")

	_, err = db.Exec(ctx, `
		INSERT INTO loyalty_accounts (
			id, tenant_id, company_id, customer_id, name, status, total_points, total_earned, total_redeemed
		) VALUES (
			$1, $2, $3, $4, 'Flow Loyalty Account', 'active', 100, 100, 0
		)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			customer_id = EXCLUDED.customer_id,
			status = 'active',
			total_points = EXCLUDED.total_points,
			total_earned = EXCLUDED.total_earned,
			total_redeemed = EXCLUDED.total_redeemed`,
		LoyaltyAccountID, tenantID, companyID, LoyaltyCustomerID)
	require.NoError(tb, err, "insert loyalty account")

	_, err = db.Exec(ctx, `
		INSERT INTO loyalty_ledgers (
			id, tenant_id, company_id, account_id, customer_id, transaction_type,
			points, balance_after, reference_type, reference_id, notes
		) VALUES (
			$1, $2, $3, $4, $5, 'EARN', 100, 100, 'MANUAL', 'flow-award-1', 'Points awarded'
		)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			account_id = EXCLUDED.account_id,
			customer_id = EXCLUDED.customer_id,
			status = 'active',
			points = EXCLUDED.points,
			balance_after = EXCLUDED.balance_after,
			reference_type = EXCLUDED.reference_type,
			reference_id = EXCLUDED.reference_id`,
		LoyaltyLedgerID, tenantID, companyID, LoyaltyAccountID, LoyaltyCustomerID)
	require.NoError(tb, err, "insert loyalty ledger")

	_, err = db.Exec(ctx, `
		INSERT INTO loyalty_rewards (
			id, tenant_id, company_id, name, points_cost, status
		) VALUES (
			$1, $2, $3, 'Free Coffee', 0, 'available'
		)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			name = EXCLUDED.name,
			points_cost = 0,
			status = 'available',
			redeemed_at = NULL`,
		LoyaltyRewardID, tenantID, companyID)
	require.NoError(tb, err, "insert loyalty reward")
}

// SeedSupportCaseFixture seeds an open support case for escalate/close flow tests.
func SeedSupportCaseFixture(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO support_cases (id, tenant_id, company_id, name, subject, status, priority)
		VALUES ($1, $2, $3, 'Support Case Flow', 'Integration support case', 'open', 'normal')
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			subject = EXCLUDED.subject,
			status = 'open',
			priority = 'normal',
			resolved_at = NULL`,
		SupportCaseID, tenantID, companyID)
	require.NoError(tb, err, "insert support case")
}

// SeedEventFixture seeds a draft event for publish/cancel flow tests.
func SeedEventFixture(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO events (id, tenant_id, company_id, name, status, starts_at, venue)
		VALUES ($1, $2, $3, 'Integration Summit', 'draft', '2026-08-01T10:00:00Z', 'Hall A')
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			name = EXCLUDED.name,
			status = 'draft',
			starts_at = EXCLUDED.starts_at`,
		EventFixtureID, tenantID, companyID)
	require.NoError(tb, err, "insert event")
}

// SeedFixedAssetFixture seeds a draft fixed asset for acquire/dispose flow tests.
func SeedFixedAssetFixture(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO fixed_assets (id, tenant_id, company_id, name, asset_code, status, purchase_cost, current_value)
		VALUES ($1, $2, $3, 'Integration Forklift', 'FA-FLOW-1', 'draft', 10000.00, 10000.00)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			name = EXCLUDED.name,
			status = 'draft',
			purchase_cost = EXCLUDED.purchase_cost,
			current_value = EXCLUDED.current_value`,
		FixedAssetID, tenantID, companyID)
	require.NoError(tb, err, "insert fixed asset")
	// The accounts acquisition, depreciation and disposal post to.
	SeedAccounts(ctx, tb, db, tenantID, companyID, []Account{
		{"1010", "Bank Account", "asset", "bank"},
		{"1500", "Fixed Assets", "asset", "fixed_asset"},
		{"1510", "Accumulated Depreciation", "asset", "accumulated_depreciation"},
		{"6200", "Depreciation Expense", "expense", "depreciation_expense"},
		{"6650", "Gain/Loss on Asset Disposal", "expense", "asset_disposal_gain_loss"},
	})
}

// SeedBudgetLineFixture seeds a draft budget for fiscal year 2026 with one
// draft line (5000 on a fresh expense account over 2026) and returns the
// budget and line ids. Ids are fresh per call: approved and locked lines
// cannot be reset or deleted.
func SeedBudgetLineFixture(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) (budgetID, lineID string) {
	tb.Helper()
	budgetID, lineID, accountID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err := db.Exec(ctx, `
		INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type)
		VALUES ($1, $2, $3, 'IT-' || left($1, 8), 'Marketing', 'expense')`,
		accountID, tenantID, companyID)
	require.NoError(tb, err, "insert budget account")
	_, err = db.Exec(ctx, `
		INSERT INTO budgets (id, tenant_id, company_id, name, fiscal_year)
		VALUES ($1, $2, $3, 'FY 2026', '2026')`,
		budgetID, tenantID, companyID)
	require.NoError(tb, err, "insert budget")
	_, err = db.Exec(ctx, `
		INSERT INTO budget_lines (id, tenant_id, company_id, name, budget_id, account_id, amount, period_start, period_end)
		VALUES ($1, $2, $3, 'Marketing Budget', $4, $5, 5000.00, '2026-01-01', '2026-12-31')`,
		lineID, tenantID, companyID, budgetID, accountID)
	require.NoError(tb, err, "insert budget line")
	return budgetID, lineID
}
