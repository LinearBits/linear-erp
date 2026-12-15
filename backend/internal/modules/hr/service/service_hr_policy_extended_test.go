package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRejectLeaveRequest_SelfReviewForbidden(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-self", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "emp-self", "status": "pending",
	})
	repo.Seed("Employee", map[string]any{
		"id": "emp-self", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := hrSvcWithRepo(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", EmployeeID: "emp-self", Role: "admin",
	})
	_, err := svc.RejectLeaveRequest(ctx, types.RejectLeaveRequest{ID: "lr-self", Reason: "no"})
	if err == nil {
		t.Fatal("expected self-review forbidden")
	}
}

func TestCreateLeaveRequest_InvalidDateRange(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := hrSvcWithRepo(repo)
	ctx := testutil.AdminContext(t)
	start := time.Date(2024, 8, 10, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, -2)
	_, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{
		EmployeeID: "emp-1", LeaveTypeID: "annual", StartDate: start, EndDate: end,
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}
