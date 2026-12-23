//go:build integration

package payroll

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type integrationPayrollFinance struct {
	plugincaps.FinancePostPort
	pool *pgxpool.Pool
}

func (f integrationPayrollFinance) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (f integrationPayrollFinance) PostJournalEntry(ctx context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	var query db.DBTX = f.pool
	if tx := db.TxFromContext(ctx); tx != nil {
		query = tx
	}
	id := uuid.NewString()
	// A draft stands in for the posting: a posted journal needs ledger lines.
	_, err := query.Exec(ctx, `INSERT INTO journals (id, tenant_id, company_id, status, total_debit, total_credit) VALUES ($1, $2, $3, 'draft', $4, $4)`, id, tenant.FromContext(ctx).TenantID, req.CompanyID, req.Lines[0].Debit)
	return plugincaps.JournalPostResult{Posted: err == nil, EntryID: id}, err
}

type payrollFailAfterOutboxInsert struct{ writer events.OutboxWriter }

func (o payrollFailAfterOutboxInsert) Enqueue(ctx context.Context, ev events.Event) error {
	if err := o.writer.Enqueue(ctx, ev); err != nil {
		return err
	}
	return errors.New("injected payroll outbox failure")
}

func TestPayrollAtomicityAndConcurrentRequestsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	entities := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	entities.Register(entityregistry.EntityDefinition{Name: "PayrollRun", TableName: "payroll_runs"})
	entities.Register(entityregistry.EntityDefinition{Name: "Payslip", TableName: "payslips"})
	entities.Register(entityregistry.EntityDefinition{Name: "Employee", TableName: "employees"})
	entities.Register(entityregistry.EntityDefinition{Name: "Department", TableName: "departments"})
	entities.Register(entityregistry.EntityDefinition{Name: "PayrollLiability", TableName: "payroll_liabilities"})
	entities.Register(entityregistry.EntityDefinition{Name: "PayrollPayment", TableName: "payroll_payments"})
	// A direct approval checks for a pending approval request and a chain.
	entities.Register(entityregistry.EntityDefinition{Name: "ApprovalWorkflow", TableName: "approval_workflows"})
	entities.Register(entityregistry.EntityDefinition{Name: "ApprovalChain", TableName: "approval_chains"})
	tenantID, companyID, runID, slipID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Payroll atomicity", "Payroll atomicity")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString(), Role: "admin"})
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM event_outbox WHERE tenant_id = $1`, tenantID)
		_ = testutil.DeleteLedger(cleanup, pool, "tenant_id = $1", tenantID)
		_, _ = pool.Exec(cleanup, `DELETE FROM payroll_liabilities WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanup, `DELETE FROM payslips WHERE id = $1`, slipID)
		_, _ = pool.Exec(cleanup, `DELETE FROM payroll_runs WHERE id = $1`, runID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := pool.Exec(ctx, `INSERT INTO payroll_runs (id, tenant_id, company_id, run_number, status) VALUES ($1, $2, $3, $1, 'calculated')`, runID, tenantID, companyID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO payslips (id, tenant_id, company_id, payroll_run_id, status, gross_pay, net_pay) VALUES ($1, $2, $3, $4, 'draft', 1500, 1500)`, slipID, tenantID, companyID, runID)
	require.NoError(t, err)
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapFinancePost, integrationPayrollFinance{pool: pool})
	writer := outbox.NewPostgresOutbox(pool)
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), Registry: registry, TxMgr: postgres.NewTxManager(pool), Outbox: payrollFailAfterOutboxInsert{writer}})
	_, err = NewPayrollRunPort(deps).ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: runID})
	require.ErrorContains(t, err, "injected payroll outbox failure")
	var journals, eventCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM journals WHERE tenant_id = $1`, tenantID).Scan(&journals))
	require.Zero(t, journals, "failed payroll must roll back the journal")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_outbox WHERE tenant_id = $1`, tenantID).Scan(&eventCount))
	require.Zero(t, eventCount, "failed payroll must roll back its outbox entry")
	deps.Outbox = writer
	port := NewPayrollRunPort(deps)
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: runID})
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	require.NotEqual(t, first == nil, second == nil, "exactly one concurrent payroll approval may succeed")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM journals WHERE tenant_id = $1`, tenantID).Scan(&journals))
	require.Equal(t, 1, journals)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_outbox WHERE tenant_id = $1`, tenantID).Scan(&eventCount))
	require.Equal(t, 2, eventCount, "one payslip.finalized and one payroll_run.approved")
	var runStatus, slipStatus string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM payroll_runs WHERE id = $1`, runID).Scan(&runStatus))
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM payslips WHERE id = $1`, slipID).Scan(&slipStatus))
	require.Equal(t, "approved", runStatus)
	require.Equal(t, "finalized", slipStatus)

	deps.Registry = pluginkit.NewServiceRegistry()
	deferred := NewPayrollRunPort(deps)
	payment := payrolltypes.PayPayrollRunRequest{PayrollRunID: runID, PaymentDate: "2026-10-01"}
	paid, err := deferred.PayPayrollRun(ctx, payment)
	require.NoError(t, err)
	require.True(t, paid.Paid)
	require.Empty(t, paid.JournalEntryID, "finance is unavailable, so the payment journal is queued")
	var recordedDate, account string
	require.NoError(t, pool.QueryRow(ctx, `SELECT payment_date::text, payment_account_id FROM payroll_runs WHERE id = $1`, runID).Scan(&recordedDate, &account))
	require.Equal(t, "2026-10-01", recordedDate)
	require.Equal(t, "cash_payroll", account)
	replayed, err := deferred.PayPayrollRun(ctx, payment)
	require.NoError(t, err)
	require.True(t, replayed.AlreadyPaid)
	payment.PaymentDate = "2026-10-02"
	_, err = deferred.PayPayrollRun(ctx, payment)
	require.ErrorContains(t, err, "different payment details")
	payment.PaymentDate, payment.PaymentAccountID = "2026-10-01", "another-account"
	_, err = deferred.PayPayrollRun(ctx, payment)
	require.ErrorContains(t, err, "different payment details")
}
