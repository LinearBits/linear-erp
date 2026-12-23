package authcore

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Staff who open the staff directory (employee:view) see only their own
// leave requests, balances, time logs, documents and contracts; managers, HR and admins see
// everyone's in their company.
func TestLeaveAndTimeRecords_OwnUnlessManagingPeople(t *testing.T) {
	cases := []struct {
		role    string
		ownOnly bool
	}{
		{"sales_rep", true},
		{"inventory_clerk", true},
		{"accountant", true},
		{"inventory_manager", true},
		{"supervisor", true},
		{"viewer", true},
		{"cashier", true},
		{"manager", false},
		{"setup_admin", false},
		{"company_admin", false},
		{"tenant_admin", false},
	}
	for _, entity := range []string{"LeaveRequest", "LeaveBalance", "LeaveBalanceAdjustment", "TimeLog", "EmployeeDocument", "EmploymentContract"} {
		for _, c := range cases {
			// Setting up a company takes its staff list, not their papers.
			if c.role == "setup_admin" && strings.HasPrefix(entity, "Employ") {
				c.ownOnly = true
			}
			t.Run(entity+"/"+c.role, func(t *testing.T) {
				ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", EmployeeID: "emp-1", Role: c.role, TenantID: "t1", CompanyID: "c1"})
				filters := ApplyDataScopeToFilters(ctx, entity, map[string]any{"status": "pending"})
				if got := filters["employee_id"] == "emp-1"; got != c.ownOnly {
					t.Fatalf("own-only filter = %v, want %v (%v)", got, c.ownOnly, filters)
				}
				if filters["status"] != "pending" {
					t.Fatalf("caller's filters dropped: %v", filters)
				}
				colleague := map[string]any{"employee_id": "emp-2", "company_id": "c1"}
				if visible := PassesDataScope(ctx, entity, colleague); visible == c.ownOnly {
					t.Fatalf("a colleague's record visible = %v, want %v", visible, !c.ownOnly)
				}
				if !PassesDataScope(ctx, entity, map[string]any{"employee_id": "emp-1", "company_id": "c1"}) {
					t.Fatal("own record must be visible")
				}
			})
		}
	}
	// A filter naming a colleague cannot widen an own-only list.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", EmployeeID: "emp-1", Role: "sales_rep", TenantID: "t1", CompanyID: "c1"})
	if got := ApplyDataScopeToFilters(ctx, "LeaveRequest", map[string]any{"employee_id": "emp-2"})["employee_id"]; got != "emp-1" {
		t.Fatalf("employee_id filter = %v, want the caller's own", got)
	}
	// Without an employee record a staff user sees none.
	ctx = tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-9", Role: "sales_rep", TenantID: "t1", CompanyID: "c1"})
	if PassesDataScope(ctx, "LeaveRequest", map[string]any{"employee_id": "", "company_id": "c1"}) {
		t.Fatal("a user without an employee sees no leave request")
	}
}
