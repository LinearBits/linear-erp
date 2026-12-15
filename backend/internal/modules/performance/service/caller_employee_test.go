package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The session carries the employee of the user's home company. In another
// company the user's own record there is the one a review names, so the
// self-review guards must compare with it.
func TestCallerEmployeeID_IsTheCallersRecordInTheCurrentCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "emp-home", "tenant_id": "t1", "company_id": "c-home", "user_id": "u1"},
		map[string]any{"id": "emp-here", "tenant_id": "t1", "company_id": "c-here", "user_id": "u1"},
	)
	port := crud.NewCRUDPort(repo)
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c-here", UserID: "u1", EmployeeID: "emp-home"}

	got, err := callerEmployeeID(tenant.WithScope(context.Background(), scope), port)
	if err != nil || got != "emp-here" {
		t.Fatalf("caller employee = %q, %v; want the record linked to the user in this company", got, err)
	}

	scope.UserID = "u-unlinked"
	got, err = callerEmployeeID(tenant.WithScope(context.Background(), scope), port)
	if err != nil || got != "" {
		t.Fatalf("caller employee = %q, %v; the session's record belongs to another company", got, err)
	}
	scope.EmployeeID = "emp-here"
	got, err = callerEmployeeID(tenant.WithScope(context.Background(), scope), port)
	if err != nil || got != "" {
		t.Fatalf("caller employee = %q, %v; that record is already linked to another user", got, err)
	}
}
