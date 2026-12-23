package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type loginSyncCall struct{ employeeID, status string }

type fakeUserWrite struct {
	plugincaps.UserWritePort
	calls []loginSyncCall
}

func (f *fakeUserWrite) SyncEmployeeLoginStatus(_ context.Context, employeeID, status string) error {
	f.calls = append(f.calls, loginSyncCall{employeeID, status})
	return nil
}

func (f *fakeUserWrite) CheckEmployeeLoginStatus(context.Context, string, string) error { return nil }

// Any save that moves an employee's employment status carries it onto their
// login (a leaver cannot sign in); a save that only resends it does not.
func TestEmployeeStatusMoveSyncsLogin(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Sam Example",
		"email": "sam@example.test", "employment_status": "active",
	})
	users := &fakeUserWrite{}
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	registry.Register(plugincaps.CapUserWrite, users)
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: registry, TxMgr: testTxManager{},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	if _, err := svc.Employees().Update(ctx, "emp-1", map[string]any{"employment_status": "active", "job_title": "Clerk"}); err != nil {
		t.Fatal(err)
	}
	if len(users.calls) != 0 {
		t.Fatalf("an unchanged status synced the login: %v", users.calls)
	}
	if _, err := svc.Employees().Update(ctx, "emp-1", map[string]any{"employment_status": " Terminated ", "termination_date": "2026-10-01"}); err != nil {
		t.Fatal(err)
	}
	if len(users.calls) != 1 || users.calls[0] != (loginSyncCall{"emp-1", "terminated"}) {
		t.Fatalf("calls = %v, want one terminated sync", users.calls)
	}
}

// Ending employment without a date ends it today; a stored date is kept.
func TestEmployeeLeaverWithoutDateLeavesToday(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Sam Example",
		"email": "sam@example.test", "employment_status": "active",
	})
	repo.Seed("Employee", map[string]any{
		"id": "emp-2", "tenant_id": "t1", "company_id": "c1", "full_name": "Lee Example",
		"email": "lee@example.test", "employment_status": "active", "termination_date": "2026-09-30",
	})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	registry.Register(plugincaps.CapUserWrite, &fakeUserWrite{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: registry, TxMgr: testTxManager{},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.Employees().Update(ctx, "emp-1", map[string]any{"employment_status": "terminated"}); err != nil {
		t.Fatal(err)
	}
	row, _ := repo.Get(ctx, "Employee", "emp-1")
	if row["termination_date"] != time.Now().UTC().Format("2006-01-02") {
		t.Fatalf("termination_date = %v, want today", row["termination_date"])
	}
	if _, err := svc.Employees().Update(ctx, "emp-2", map[string]any{"employment_status": "resigned"}); err != nil {
		t.Fatal(err)
	}
	row, _ = repo.Get(ctx, "Employee", "emp-2")
	if row["termination_date"] != "2026-09-30" {
		t.Fatalf("stored date replaced: %v", row["termination_date"])
	}
	for _, patch := range []map[string]any{
		{"employment_status": "resigned", "termination_date": ""},
		{"termination_date": nil},
	} {
		row, err := svc.Employees().Update(ctx, "emp-2", patch)
		if err != nil || row["termination_date"] != "2026-09-30" {
			t.Fatalf("blank update must retain the recorded last working day: got %v, err %v", row["termination_date"], err)
		}
	}
}
