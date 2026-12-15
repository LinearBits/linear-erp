package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestEmployeeStatusEvents_PublishesTerminatedEvent(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{
		"id": "emp-term", "tenant_id": "t1", "company_id": "c1", "name": "Sam", "email": "sam@example.test",
		"full_name": "Sam Example", "employment_status": "active",
	})
	rec := testutil.NewEventRecorder()
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: registry,
		EventBus: rec.Bus,
		TxMgr:    testTxManager{},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.Employees().Update(ctx, "emp-term", map[string]any{"employment_status": "terminated"}); err != nil {
		t.Fatal(err)
	}
	if len(rec.Events()) == 0 {
		t.Fatal("expected EmployeeTerminated event")
	}
}

func TestRegisterFunctions_approveLeaveRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = attendanceListFilter
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-1", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "pending",
		"leave_type_id": "annual",
		"start_date":    time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC),
		"end_date":      time.Date(2024, 9, 2, 0, 0, 0, 0, time.UTC),
	})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "t1", "company_id": "c1", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("LeaveBalance", map[string]any{
		"id": "lb-1", "tenant_id": "t1", "company_id": "c1",
		"employee_id": "e1", "leave_type_id": "annual", "year": 2024, "balance": 10.0, "used_days": 0.0,
	})

	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    testTxManager{},
	}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "manager",
	})
	payload, _ := json.Marshal(map[string]any{"id": "lr-1"})
	out, err := reg.Dispatch(ctx, "approveLeaveRequest", payload)
	if err != nil {
		t.Fatal(err)
	}
	res := out.(*types.LeaveRequestResponse)
	if res.Status != "approved" {
		t.Fatalf("got %#v", res)
	}
}

func TestRegisterFunctions_rejectLeaveRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-2", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "pending",
	})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1"})
	svc := hrSvcWithRepo(repo)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "manager",
	})
	payload, _ := json.Marshal(map[string]any{"id": "lr-2", "reason": "understaffed"})
	out, err := reg.Dispatch(ctx, "rejectLeaveRequest", payload)
	if err != nil {
		t.Fatal(err)
	}
	res := out.(*types.LeaveRequestResponse)
	if res.Status != "rejected" {
		t.Fatalf("got %#v", res)
	}
}
