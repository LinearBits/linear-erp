//go:build integration

package payroll

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPayrollChronologyPreservesDependentPeriodsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	previous := entityregistry.DefaultRegistry()
	entities := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(previous) })
	for name, table := range map[string]string{"PayrollRun": "payroll_runs", "Payslip": "payslips", "Employee": "employees", "ApprovalWorkflow": "approval_workflows", "ApprovalChain": "approval_chains"} {
		entities.Register(entityregistry.EntityDefinition{Name: name, TableName: table})
	}
	tenantID, companyID, earlierID, laterID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Payroll chronology", "Payroll chronology")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString(), Role: "admin"})
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM event_outbox WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanup, `DELETE FROM payroll_runs WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := pool.Exec(ctx, `INSERT INTO payroll_runs (id, tenant_id, company_id, run_number, status, period_start, period_end) VALUES ($1, $3, $4, 'PR-JAN', 'calculated', '2026-01-01', '2026-01-31'), ($2, $3, $4, 'PR-FEB', 'calculated', '2026-02-01', '2026-02-28')`, earlierID, laterID, tenantID, companyID)
	require.NoError(t, err)
	port := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), DB: pool, TxMgr: postgres.NewTxManager(pool), Outbox: outbox.NewPostgresOutbox(pool)}))
	_, err = port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: laterID})
	require.ErrorContains(t, err, "earlier")
	_, err = port.CancelPayrollRun(ctx, payrolltypes.CancelPayrollRunRequest{PayrollRunID: earlierID})
	require.ErrorContains(t, err, "later")
	_, err = pool.Exec(ctx, `UPDATE payroll_runs SET status = 'approved' WHERE id = $1`, earlierID)
	require.NoError(t, err)
	_, err = port.ReversePayrollRun(ctx, payrolltypes.ReversePayrollRunRequest{PayrollRunID: earlierID, Reason: "Correct salary", ReversalDate: "2026-02-28"})
	require.ErrorContains(t, err, "later")
	var events int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_outbox WHERE tenant_id = $1`, tenantID).Scan(&events))
	require.Zero(t, events)
	_, err = port.CancelPayrollRun(ctx, payrolltypes.CancelPayrollRunRequest{PayrollRunID: laterID})
	require.NoError(t, err, "the most recent draft remains cancellable")
	_, err = port.ReversePayrollRun(ctx, payrolltypes.ReversePayrollRunRequest{PayrollRunID: earlierID, Reason: "Correct salary", ReversalDate: "2026-02-28"})
	require.NoError(t, err, "removing the dependent draft permits correction of the earlier period")
}
