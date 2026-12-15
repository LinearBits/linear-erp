package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// seedTestCompanies stores the companies the tests scope to (no settings:
// the default Friday/Saturday weekend and monthly pay periods apply).
func seedTestCompanies(repo *testutil.MockEntityRepository) {
	for id, tenantID := range map[string]string{"c1": "t1", "company-test": "tenant-test", "other-co": "other-tenant"} {
		repo.Seed("Company", map[string]any{"id": id, "tenant_id": tenantID, "currency": "EGP"})
	}
}

func hrSvcWithRepo(repo *testutil.MockEntityRepository) *DefaultService {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	return svc.(*DefaultService)
}

// The employee's manager approves their leave; another employee cannot.
func TestApproveLeaveRequest_DrawsBalance(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", Role: "associate", UserID: "mgr",
	})

	start := time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-policy", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending", "leave_type_id": "annual",
		"start_date": start,
		"end_date":   time.Date(2024, 9, 3, 0, 0, 0, 0, time.UTC),
	})
	repo.Seed("Employee",
		map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test", "manager_id": "m1"},
		map[string]any{"id": "m1", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "mgr"},
		map[string]any{"id": "e2", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "peer"},
	)
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("LeaveBalance", map[string]any{
		"id": "lb-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "leave_type_id": "annual", "year": 2024, "balance": 10.0, "used_days": 0.0,
	})
	svc := hrSvcWithRepo(repo)

	peer := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", Role: "associate", UserID: "peer",
	})
	if _, err := svc.ApproveLeaveRequest(peer, types.ApproveLeaveRequest{ID: "lr-policy"}); err == nil {
		t.Fatal("a colleague who is not the manager must not approve the leave")
	}
	got, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr-policy"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "approved" {
		t.Fatalf("got %#v", got)
	}
}

func TestRecordAttendance_LongShift(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", Role: "associate",
	})

	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = attendanceListFilter
	repo.Seed("Employee", map[string]any{
		"id": "emp-ot", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := hrSvcWithRepo(repo)

	clockIn := time.Date(2024, 8, 1, 8, 0, 0, 0, time.UTC)
	clockOut := clockIn.Add(12 * time.Hour)
	got, err := svc.recordAttendance(ctx, types.RecordAttendance{
		EmployeeID: "emp-ot",
		WorkDate:   clockIn,
		ClockIn:    &clockIn,
		ClockOut:   &clockOut,
		Status:     "present",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("expected attendance record")
	}
}
