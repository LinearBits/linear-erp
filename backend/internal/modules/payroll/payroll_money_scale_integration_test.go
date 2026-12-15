//go:build integration

package payroll

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A three-decimal currency (KWD) keeps its fils in every payroll money
// column; the run's and the payslip's contribution and taxable-pay columns
// used to hold two decimals and rounded on write.
func TestPayrollMoneyColumnsKeepThreeDecimals(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, runID, slipID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Payroll scale", "Payroll scale")
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM payslips WHERE id = $1`, slipID)
		_, _ = pool.Exec(cleanup, `DELETE FROM payroll_runs WHERE id = $1`, runID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	_, err := pool.Exec(ctx, `INSERT INTO payroll_runs (id, tenant_id, company_id, run_number, status, total_employer_contributions)
		VALUES ($1, $2, $3, $1, 'calculated', 45.678)`, runID, tenantID, companyID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO payslips (id, tenant_id, company_id, payroll_run_id, status, gross_pay, net_pay, taxable_pay, employer_contributions)
		VALUES ($1, $2, $3, $4, 'draft', 1234.567, 1234.567, 1234.567, 45.678)`, slipID, tenantID, companyID, runID)
	require.NoError(t, err)

	var runTotal, taxable, employer string
	require.NoError(t, pool.QueryRow(ctx, `SELECT total_employer_contributions::text FROM payroll_runs WHERE id = $1`, runID).Scan(&runTotal))
	require.NoError(t, pool.QueryRow(ctx, `SELECT taxable_pay::text, employer_contributions::text FROM payslips WHERE id = $1`, slipID).Scan(&taxable, &employer))
	require.Equal(t, "45.6780", runTotal)
	require.Equal(t, "1234.5670", taxable)
	require.Equal(t, "45.6780", employer)
}
