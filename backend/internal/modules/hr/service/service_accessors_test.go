package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestDefaultService_CRUDAccessors(t *testing.T) {
	svc := hrSvcWithRepo(testutil.NewMockEntityRepository())
	if svc.Employees() == nil || svc.Departments() == nil || svc.LeaveRequests() == nil || svc.Attendance() == nil {
		t.Fatal("expected CRUD accessors")
	}
}

func TestDefaultService_DepartmentsList(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Department", map[string]any{
		"id": "d1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Sales",
	})
	svc := hrSvcWithRepo(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", Role: "admin",
	})
	items, total, err := svc.Departments().List(ctx, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || total != 1 {
		t.Fatalf("items=%d total=%d", len(items), total)
	}
}

func TestDefaultService_LeaveRequestsList(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-list", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending",
	})
	svc := hrSvcWithRepo(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", Role: "admin",
	})
	items, total, err := svc.LeaveRequests().List(ctx, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || total != 1 {
		t.Fatalf("items=%d total=%d", len(items), total)
	}
}

func TestEmployeeStatusEvents_SkipsWhenAlreadyTerminated(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{
		"id": "emp-x", "tenant_id": "t1", "company_id": "c1", "name": "Jane", "email": "jane@example.test",
		"full_name": "Jane Example", "employment_status": "terminated",
	})
	rec := testutil.NewEventRecorder()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
			return r
		}(),
		EventBus: rec.Bus,
		TxMgr:    testTxManager{},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.Employees().Update(ctx, "emp-x", map[string]any{"employment_status": "terminated"}); err != nil {
		t.Fatal(err)
	}
	// The edit is still a record update (entity.updated); it must not be a
	// second termination.
	for _, e := range rec.Events() {
		if e.Type == events.EmployeeTerminated {
			t.Fatal("expected no duplicate event")
		}
	}
}
