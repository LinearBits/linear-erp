package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fakeWorkflowOwners struct {
	owner              string
	err                error
	tenantID, workflow string
}

func (f *fakeWorkflowOwners) WorkflowOwner(_ context.Context, tenantID, workflowID string) (string, error) {
	f.tenantID, f.workflow = tenantID, workflowID
	return f.owner, f.err
}

// The failed-run alert asks workflow (workflow.owner) for the owner, in the
// run's tenant. Without workflow there is no owner, so admins hear instead.
func TestWorkflowOwnerThroughWorkflowPort(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})

	if owner, err := workflowOwner(ctx, pluginkit.NewServiceRegistry(), "wf-1"); err != nil || owner != "" {
		t.Fatalf("without workflow: owner %q, err %v; want none", owner, err)
	}

	reg := pluginkit.NewServiceRegistry()
	owners := &fakeWorkflowOwners{owner: "user-7"}
	reg.Register(plugincaps.CapWorkflowOwner, owners)
	if owner, err := workflowOwner(ctx, reg, "wf-1"); err != nil || owner != "user-7" {
		t.Fatalf("owner %q, err %v; want user-7", owner, err)
	}
	if owners.tenantID != "tenant-1" || owners.workflow != "wf-1" {
		t.Fatalf("asked for %s/%s, want tenant-1/wf-1", owners.tenantID, owners.workflow)
	}

	owners.err = pgx.ErrNoRows
	if _, err := workflowOwner(ctx, reg, "wf-gone"); !errors.Is(err, pgx.ErrNoRows) || !strings.Contains(err.Error(), "read workflow owner") {
		t.Fatalf("a missing workflow: err %v, want the read error", err)
	}
}

type fakePayslips struct {
	recipients       []plugincaps.PayslipRecipient
	err              error
	companyID, runID string
	calls            int
}

func (f *fakePayslips) PayslipRecipients(_ context.Context, companyID, runID string) ([]plugincaps.PayslipRecipient, error) {
	f.calls++
	f.companyID, f.runID = companyID, runID
	return f.recipients, f.err
}

// Who a run paid comes from payroll (payroll.payslips). Without payroll the
// event has nobody to tell; payroll's failure is retried.
func TestPayslipNotifierAsksPayroll(t *testing.T) {
	paid := events.Event{TenantID: "tenant-1", CompanyID: "company-1", EntityID: "run-1"}

	deps := depstest.Complete(pluginkit.ServiceDeps{})
	if err := (payslipNotifier{deps: deps}).onRunPaid(context.Background(), paid); err != nil {
		t.Fatalf("without payroll: %v", err)
	}

	payroll := &fakePayslips{}
	deps.Registry.Register(plugincaps.CapPayrollPayslips, payroll)
	if err := (payslipNotifier{deps: deps}).onRunPaid(context.Background(), paid); err != nil {
		t.Fatalf("a run nobody with a login was paid in: %v", err)
	}
	if payroll.companyID != "company-1" || payroll.runID != "run-1" {
		t.Fatalf("asked payroll for %s/%s, want company-1/run-1", payroll.companyID, payroll.runID)
	}

	payroll.err = errors.New("payroll down")
	if err := (payslipNotifier{deps: deps}).onRunPaid(context.Background(), paid); err == nil || !strings.Contains(err.Error(), "list payslips of run run-1") {
		t.Fatalf("payroll failure: err %v, want it returned for a retry", err)
	}
}

// activeCompanyPool answers the store signup's company check: the company is
// active. Any other statement fails the test.
type activeCompanyPool struct{ t *testing.T }

type activeRow struct{}

func (activeRow) Scan(dest ...any) error {
	*(dest[0].(*bool)) = true
	return nil
}

func (p activeCompanyPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if !strings.Contains(sql, "FROM companies") {
		p.t.Fatalf("unexpected query: %s", sql)
	}
	return activeRow{}
}

func (p activeCompanyPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	p.t.Fatalf("unexpected query: %s", sql)
	return nil, nil
}

func (p activeCompanyPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.t.Fatalf("unexpected exec: %s", sql)
	return pgconn.CommandTag{}, nil
}

func (activeCompanyPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (activeCompanyPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

type fakeCustomerSignup struct {
	taken                      bool
	tenantID, companyID, email string
}

func (f *fakeCustomerSignup) CustomerEmailTaken(_ context.Context, tenantID, companyID, email string) (bool, error) {
	f.tenantID, f.companyID, f.email = tenantID, companyID, email
	return f.taken, nil
}

// A store signup checks the email against the store's customers
// (customers.signup). A store without the customers module takes no customer
// signups.
func TestStoreSignupChecksCustomersThroughTheCustomersPort(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config()}), nil, &provisioningSystemRepo{}).(*DefaultService)
	svc.txMgr = &recordingTxManager{}
	svc.dbPool = activeCompanyPool{t: t}
	req := types.PublicRegisterCustomerRequest{CompanyID: "company-1", Email: "ana@example.test", FullName: "Ana", Password: "secret-password"}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	_, err := svc.registerStoreCustomer(ctx, "tenant-1", req)
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "does not accept signups") {
		t.Fatalf("without customers: err %v, want the store to refuse signups", err)
	}

	customers := &fakeCustomerSignup{taken: true}
	svc.registry.Register(plugincaps.CapCustomerSignup, customers)
	if _, err := svc.registerStoreCustomer(ctx, "tenant-1", req); !errors.Is(err, errEmailTaken) {
		t.Fatalf("a taken email: err %v, want errEmailTaken", err)
	}
	if customers.tenantID != "tenant-1" || customers.companyID != "company-1" || customers.email != "ana@example.test" {
		t.Fatalf("asked customers for %s/%s/%s", customers.tenantID, customers.companyID, customers.email)
	}
}
