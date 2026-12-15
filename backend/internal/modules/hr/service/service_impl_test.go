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

func attendanceListFilter(entity string, filters map[string]any, items []map[string]any) []map[string]any {
	if entity != "Attendance" {
		return items
	}
	var out []map[string]any
	for _, it := range items {
		ok := true
		if want, has := filters["employee_id"]; has {
			if crud.Stringify(it["employee_id"]) != crud.Stringify(want) {
				ok = false
			}
		}
		if want, has := filters["work_date"]; has {
			iw := crud.Stringify(it["work_date"])
			ww := crud.Stringify(want)
			if len(iw) >= 10 {
				iw = iw[:10]
			}
			if len(ww) >= 10 {
				ww = ww[:10]
			}
			if iw != ww {
				ok = false
			}
		}
		wd := crud.Stringify(it["work_date"])
		if len(wd) >= 10 {
			wd = wd[:10]
		}
		if gte, has := filters["work_date_gte"]; has && wd != "" {
			if crud.Stringify(gte) > wd {
				ok = false
			}
		}
		if lte, has := filters["work_date_lte"]; has && wd != "" {
			if wd > crud.Stringify(lte) {
				ok = false
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

func TestDefaultService_CreateLeaveRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "lt-v", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.ListFilterFunc = attendanceListFilter
	// The employee must be in the caller's company.
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := testutil.AdminContext(t)

	start := time.Date(2024, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 5)

	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{
		EmployeeID:  "emp-1",
		LeaveTypeID: "lt-v",
		StartDate:   start,
		EndDate:     end,
		Reason:      "vacation",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.EmployeeID != "emp-1" || got.Status != "pending" {
		t.Fatalf("unexpected leave request: %#v", got)
	}
}

func TestDefaultService_ApproveLeaveRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = attendanceListFilter
	start := time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC)
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending", "leave_type_id": "annual",
		"start_date": start, "end_date": start,
	})
	// Approve now validates the request's employee is in scope.
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("LeaveBalance", map[string]any{
		"id": "lb1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "leave_type_id": "annual", "year": 2024, "balance": 5.0, "used_days": 0.0,
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := testutil.AdminContext(t)

	got, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"})
	if err != nil {
		t.Fatal(err)
	}
	// The approver is the authenticated caller, never the client-supplied id.
	if got.Status != "approved" || got.ReviewerID != "user-test" {
		t.Fatalf("got %#v", got)
	}
}

func TestDefaultService_ApproveLeaveRequest_NotFound(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := testutil.AdminContext(t)
	_, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "missing"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDefaultService_RejectLeaveRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr2", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending",
	})
	// Reject now validates the request's employee is in scope.
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := testutil.AdminContext(t)

	got, err := svc.RejectLeaveRequest(ctx, types.RejectLeaveRequest{ID: "lr2", Reason: "overlap"})
	if err != nil {
		t.Fatal(err)
	}
	// The employee's own reason is kept; the reviewer is the caller, not the
	// client-supplied id.
	if got.Status != "rejected" || got.RejectionReason != "overlap" || got.Reason != "" || got.ReviewerID != "user-test" {
		t.Fatalf("got %#v", got)
	}
}

func TestDefaultService_RecordAttendance_Create(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = attendanceListFilter
	repo.Seed("Employee", map[string]any{
		"id": "emp-a", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := testutil.AdminContext(t)
	wd := time.Date(2024, 8, 1, 0, 0, 0, 0, time.UTC)

	got, err := svc.(*DefaultService).recordAttendance(ctx, types.RecordAttendance{
		EmployeeID: "emp-a",
		WorkDate:   wd,
		Status:     "present",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.EmployeeID != "emp-a" {
		t.Fatalf("got %#v", got)
	}
}

func TestDefaultService_RecordAttendance_Upsert(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = attendanceListFilter
	wd := time.Date(2024, 8, 2, 0, 0, 0, 0, time.UTC)
	repo.Seed("Attendance", map[string]any{
		"id": "att1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "emp-b", "work_date": wd, "status": "present",
	})
	repo.Seed("Employee", map[string]any{
		"id": "emp-b", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := testutil.AdminContext(t)

	got, err := svc.(*DefaultService).recordAttendance(ctx, types.RecordAttendance{
		EmployeeID: "emp-b",
		WorkDate:   wd,
		Status:     "late",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "late" {
		t.Fatalf("got %#v", got)
	}
}

func TestDefaultService_ScopedTenantIDsOnWrite(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "lt", "tenant_id": "other-tenant", "company_id": "other-co", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("Employee", map[string]any{
		"id": "e", "tenant_id": "other-tenant", "company_id": "other-co",
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "other-tenant", CompanyID: "other-co", UserID: "u", Role: "admin",
	})
	start := time.Date(2024, 7, 1, 0, 0, 0, 0, time.UTC)
	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{
		EmployeeID: "e", LeaveTypeID: "lt", StartDate: start, EndDate: start.AddDate(0, 0, 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Verify through repo since ToLeaveRequestResponse doesn't include tenant_id
	raw, _ := repo.Get(ctx, "LeaveRequest", got.ID)
	if crud.Stringify(raw["tenant_id"]) != "other-tenant" || crud.Stringify(raw["company_id"]) != "other-co" {
		t.Fatalf("scope not applied: %#v", raw)
	}
}
