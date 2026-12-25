//go:build integration

package payroll

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A run's recipients are its live payslips whose employee has a login.
func TestPayslipRecipientsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, runID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Payslip Tenant", "Payslip Shop")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"payslips", "payroll_runs", "employees", "workspace_members", "tax_zones", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	user, formerUser, unpaidUser, unpaid := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, u := range []string{user, formerUser, unpaidUser} {
		exec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'x')`, u, tenantID, u+"@example.test")
	}
	withLogin, withoutLogin, withDeletedSlip := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO employees (id, tenant_id, company_id, user_id) VALUES ($1, $2, $3, $4), ($5, $2, $3, NULL), ($6, $2, $3, $7)`,
		withLogin, tenantID, companyID, user, withoutLogin, withDeletedSlip, formerUser)
	exec(`INSERT INTO payroll_runs (id, tenant_id, company_id, run_number, status) VALUES ($1, $2, $3, $1, 'paid')`, runID, tenantID, companyID)
	paid, noLogin, deleted := uuid.NewString(), uuid.NewString(), uuid.NewString()
	slip := `INSERT INTO payslips (id, tenant_id, company_id, payroll_run_id, employee_id, period_start, period_end, status, gross_pay, net_pay, deleted_at)
		VALUES ($1, $2, $3, $4, $5, '2026-10-01', '2026-10-31', 'paid', 100, 100, $6)`
	exec(slip, paid, tenantID, companyID, runID, withLogin, nil)
	exec(slip, noLogin, tenantID, companyID, runID, withoutLogin, nil)
	exec(slip, deleted, tenantID, companyID, runID, withDeletedSlip, time.Now())
	exec(`INSERT INTO employees (id, tenant_id, company_id, user_id) VALUES ($1, $2, $3, $4)`, unpaid, tenantID, companyID, unpaidUser)
	exec(`INSERT INTO payslips (id, tenant_id, company_id, payroll_run_id, employee_id, period_start, period_end, status, gross_pay, net_pay)
		VALUES ($1, $2, $3, $4, $1, '2026-10-01', '2026-10-31', 'finalized', 100, 100)`, unpaid, tenantID, companyID, runID)

	got, err := NewPayslipRecipientsPort(pool).PayslipRecipients(ctx, companyID, runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].PayslipID != paid || got[0].UserID != user ||
		got[0].PeriodStart.Format(time.DateOnly) != "2026-10-01" || got[0].PeriodEnd.Format(time.DateOnly) != "2026-10-31" {
		t.Fatalf("recipients = %+v, want the paid payslip of the employee with a login", got)
	}
}
