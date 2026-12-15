package service

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type sessionCreateConflictCRUD struct {
	plugincaps.CRUDPort
	constraint string
}

func TestOpenSessionOpeningBalanceFollowsCurrency(t *testing.T) {
	for _, tc := range []struct {
		name     string
		currency string
		amount   float64
		wantErr  bool
	}{
		{name: "fractional cent", currency: "USD", amount: 100.001, wantErr: true},
		{name: "float noise", currency: "USD", amount: 100.0000000001},
		{name: "fractional yen", currency: "JPY", amount: 100.5, wantErr: true},
		{name: "four decimal currency", currency: "CLF", amount: 100.0001},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedCashierEmployee(repo, "cashier-1", "u-cashier")
			repo.Seed("Register", map[string]any{"id": "reg-open-1", "tenant_id": "t1", "company_id": "c1", "status": "closed"})
			svc := NewService(POSTestDeps(crud.NewCRUDPort(repo)), testPOSRepo(repo)).(*DefaultService)
			svc.financeLookup = TestBaseCurrencyLookup{FinanceLookupPort: svc.financeLookup, Code: tc.currency}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
			_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-open-1", CashierID: "cashier-1", OpeningBalance: tc.amount})
			validError := err == nil
			if tc.wantErr {
				validError = apperr.IsBadRequest(err)
			}
			if !validError {
				t.Fatalf("opening %s drawer with %v: err=%v, wantErr=%v", tc.currency, tc.amount, err, tc.wantErr)
			}
			rows, _, listErr := repo.List(ctx, "CashierSession", map[string]any{"register_id": "reg-open-1"}, 10, 0)
			wantRows := 1
			if tc.wantErr {
				wantRows = 0
			}
			if listErr != nil || len(rows) != wantRows {
				t.Fatalf("opening %s drawer persisted rows=%v, err=%v", tc.currency, rows, listErr)
			}
			if !tc.wantErr && rows[0]["opening_balance"] != roundSnapshotMoney(tc.amount) {
				t.Fatalf("stored opening balance = %v, want %v", rows[0]["opening_balance"], roundSnapshotMoney(tc.amount))
			}
		})
	}
}

func (p sessionCreateConflictCRUD) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if entity == "CashierSession" {
		return nil, &pgconn.PgError{Code: "23505", ConstraintName: p.constraint}
	}
	return p.CRUDPort.Create(ctx, entity, payload)
}

func TestOpenSessionOnlyLabelsRegisterUniqueConflictAsOpenSession(t *testing.T) {
	for _, tc := range []struct {
		constraint       string
		registerConflict bool
	}{
		{constraint: "uq_cashier_sessions_one_open_per_register", registerConflict: true},
		{constraint: "cashier_sessions_pkey", registerConflict: false},
	} {
		t.Run(tc.constraint, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedCashierEmployee(repo, "emp-u1", "u1")
			seedCashierEmployee(repo, "cashier-1", "u-cashier")
			repo.Seed("Register", map[string]any{
				"id": "reg-open-1", "tenant_id": "t1", "company_id": "c1", "status": "closed",
			})
			port := sessionCreateConflictCRUD{CRUDPort: crud.NewCRUDPort(repo), constraint: tc.constraint}
			svc := NewService(POSTestDeps(port), testPOSRepo(repo))
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "t1", UserID: "u1", Role: "tenant_admin",
			})
			_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-open-1", CashierID: "cashier-1", OpeningBalance: 100})
			if err == nil {
				t.Fatal("expected the session insert to fail")
			}
			if got := strings.Contains(err.Error(), "register already has an open cashier session"); got != tc.registerConflict {
				t.Fatalf("constraint %s returned %v", tc.constraint, err)
			}
		})
	}
}

func TestListOpenSessionsFromPayload_DerivesCompanyFromRegisterWhenHeaderMissing(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{
		"id":         "reg-1",
		"tenant_id":  "t1",
		"company_id": "c1",
	})
	repo.Seed("CashierSession", map[string]any{
		"id":          "sess-1",
		"tenant_id":   "t1",
		"company_id":  "c1",
		"register_id": "reg-1",
		"status":      "open",
	})

	svc := NewService(POSTestDeps(countOnRequestCRUD{crud.NewCRUDPort(repo)}), testPOSRepo(repo)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "tenant_admin",
	})

	out, err := svc.ListOpenSessionsFromPayload(ctx, map[string]any{
		"register_id": "reg-1",
	})
	if err != nil {
		t.Fatalf("ListOpenSessionsFromPayload: %v", err)
	}
	payload, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map payload, got %T", out)
	}
	sessions, ok := payload["sessions"].([]map[string]any)
	if !ok {
		t.Fatalf("expected sessions slice, got %T", payload["sessions"])
	}
	if len(sessions) != 1 || sessions[0]["id"] != "sess-1" {
		t.Fatalf("sessions=%v", sessions)
	}
	if payload["total"] != int64(1) {
		t.Fatalf("total = %v, want 1", payload["total"])
	}
	listed, err := svc.GetSessions(tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"}),
		types.GetSessionsRequest{CompanyID: "c1", Status: "open"})
	if err != nil || len(listed.Sessions) != 1 || listed.Total != 1 {
		t.Fatalf("session list = %+v (err %v), want one session and a total of 1", listed, err)
	}
}

// countOnRequestCRUD answers a list's total only when the filters ask for it
// (include_total), as the entity repository does.
type countOnRequestCRUD struct{ plugincaps.CRUDPort }

func (p countOnRequestCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := p.CRUDPort.List(ctx, entity, filters, limit, offset)
	if filters["include_total"] != true {
		total = 0
	}
	return rows, total, err
}

func TestListOpenSessionsFromPayload_RequiresCompanyOrRegister(t *testing.T) {
	svc := NewService(POSTestDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository())), testPOSRepo(testutil.NewMockEntityRepository()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "tenant_admin",
	})

	_, err := svc.ListOpenSessionsFromPayload(ctx, map[string]any{})
	if err == nil {
		t.Fatal("expected missing company scope error")
	}
}

func TestOpenSession_DerivesCompanyFromRegisterWhenHeaderMissing(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{
		"id":         "reg-open-1",
		"tenant_id":  "t1",
		"company_id": "c1",
		"status":     "closed",
	})
	seedCashierEmployee(repo, "cashier-1", "u-cashier")

	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "tenant_admin",
	})

	out, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-open-1", CashierID: "cashier-1", OpeningBalance: 100})
	if err != nil {
		t.Fatalf("OpenSession: %v", err)
	}
	if out.Session.CompanyID != "c1" || out.Session.TenantID != "t1" {
		t.Fatalf("expected t1/c1 from register scope, got %s/%s", out.Session.TenantID, out.Session.CompanyID)
	}
}

type recordingWorkflowPort struct {
	called int
}

func (r *recordingWorkflowPort) ExecuteByTrigger(context.Context, plugincaps.WorkflowExecutionRequest) (plugincaps.WorkflowExecutionResult, error) {
	r.called++
	return plugincaps.WorkflowExecutionResult{}, nil
}

func (r *recordingWorkflowPort) GetExecutionStatus(context.Context, string) (map[string]any, error) {
	return nil, nil
}

// A close starts no workflow itself: workflows start from the
// pos.session.closed event it publishes.
func TestCloseSession_StartsNoWorkflowDirectly(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id":          "sess-close-1",
		"tenant_id":   "t1",
		"company_id":  "c1",
		"register_id": "reg-1",
		"cashier_id":  "emp-u1",
		"status":      "open",
	})
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1",
	})

	wf := &recordingWorkflowPort{}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapWorkflow, wf)
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg, TxMgr: testutil.NoOpTxManager{}}), testPOSRepo(repo))
	overridePort(reg, plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(crud.NewCRUDPort(repo)))
	overridePort(reg, plugincaps.CapFinanceLookup, TestBaseCurrencyLookup{Code: "USD"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "platform_admin",
	})

	if _, err := svc.CloseSession(ctx, "sess-close-1", map[string]any{
		"register_id": "reg-1",
	}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	if wf.called != 0 {
		t.Fatalf("close called the workflow port directly, called=%d", wf.called)
	}
}
