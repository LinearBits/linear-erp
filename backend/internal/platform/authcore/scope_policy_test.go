package authcore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestOwnDataScopeWithoutPrincipalMatchesNoRecords(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "sales_rep", TenantID: "t1", CompanyID: "c1"})
	filters := ApplyDataScopeToFilters(ctx, "Invoice", nil)
	if filters["id"] != "00000000-0000-0000-0000-000000000000" {
		t.Fatalf("own scope without a principal must fail closed: %#v", filters)
	}
	if PassesDataScope(ctx, "Invoice", map[string]any{"created_by": "", "company_id": "c1"}) {
		t.Fatal("a principal-free own scope cannot read records")
	}
}

func TestApplyDataScopeToFilters_OwnScope(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-1",
		Role:   "sales_rep",
	})
	filters := ApplyDataScopeToFilters(ctx, "salesorder", map[string]any{})
	if filters["created_by"] != "user-1" {
		t.Fatalf("expected created_by=user-1, got %v", filters["created_by"])
	}
}

func TestPassesDataScope_OwnRecord(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-1",
		Role:   "sales_rep",
	})
	if !PassesDataScope(ctx, "salesorder", map[string]any{"created_by": "user-1"}) {
		t.Fatal("expected own record to pass")
	}
	if PassesDataScope(ctx, "salesorder", map[string]any{"created_by": "other-user"}) {
		t.Fatal("expected other user's record to fail")
	}
}

func TestStripUnpermittedFields_RemovesDenied(t *testing.T) {
	loader := NewRolePolicyLoader(nil)
	loader.mu.Lock()
	// Cache key is tenant-scoped ("type:<tenantID>:<roleType>") to prevent
	// cross-tenant ABAC policy leakage; the seeded scope uses TenantID "t1".
	loader.cache["type:t1:manager"] = &cachedRolePolicy{
		policy: &RolePolicy{
			FieldPermissions: map[string]map[string]bool{
				"employee": {"salary": false, "name": true},
			},
		},
		loadedAt: time.Now(),
	}
	loader.mu.Unlock()
	prev := GetRolePolicyLoaderForInvalidation()
	SetRolePolicyLoader(loader)
	t.Cleanup(func() { SetRolePolicyLoader(prev) })
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		Role:     "manager",
		TenantID: "t1",
	})
	out := StripUnpermittedFields(ctx, "employee", map[string]any{
		"name":   "Ada",
		"salary": 100000,
	}, ActionEdit)
	if _, ok := out["salary"]; ok {
		t.Fatal("expected salary to be stripped")
	}
	if out["name"] != "Ada" {
		t.Fatal("expected name to remain")
	}
}

// Expense claims are self-service: staff see their own claims, the roles that
// decide claims (expense:approve) see every claim.
func TestExpenseClaims_OwnUnlessApprover(t *testing.T) {
	cases := []struct {
		role    string
		ownOnly bool
	}{
		{"supervisor", true},
		{"sales_rep", true},
		{"inventory_clerk", true},
		{"manager", false},
		{"accountant", false},
		{"company_admin", false},
		{"tenant_admin", false},
	}
	for _, c := range cases {
		t.Run(c.role, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", Role: c.role, TenantID: "t1", CompanyID: "c1"})
			filters := ApplyDataScopeToFilters(ctx, "expense", map[string]any{})
			if got := filters["created_by"] == "user-1"; got != c.ownOnly {
				t.Fatalf("own-only filter = %v, want %v (%v)", got, c.ownOnly, filters)
			}
			other := PassesDataScope(ctx, "expense", map[string]any{"created_by_id": "user-2", "company_id": "c1"})
			if other == c.ownOnly {
				t.Fatalf("another user's claim visible = %v, want %v", other, !c.ownOnly)
			}
			if !PassesDataScope(ctx, "expense", map[string]any{"created_by_id": "user-1", "company_id": "c1"}) {
				t.Fatal("own claim must be visible")
			}
			if c.ownOnly && !HasPermissionCtx(ctx, "expense", ActionCreate) {
				t.Fatal("staff must be able to file claims")
			}
			if c.role == "supervisor" && HasPermissionCtx(ctx, "expense", ActionApprove) {
				t.Fatal("supervisors do not decide claims")
			}
		})
	}
}

// Payslips are self-service: an employee sees their own pay; payroll staff
// (payrollrun:view) see every payslip.
func TestPayslips_OwnUnlessPayroll(t *testing.T) {
	cases := []struct {
		role    string
		ownOnly bool
	}{
		{"cashier", true},
		{"sales_rep", true},
		{"supervisor", true},
		{"manager", false},
		{"accountant", false},
		{"tenant_admin", false},
	}
	for _, c := range cases {
		t.Run(c.role, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", EmployeeID: "emp-1", Role: c.role, TenantID: "t1", CompanyID: "c1"})
			filters := ApplyDataScopeToFilters(ctx, "payslip", map[string]any{})
			if got := filters["employee_id"] == "emp-1"; got != c.ownOnly {
				t.Fatalf("own-only filter = %v, want %v (%v)", got, c.ownOnly, filters)
			}
			if other := PassesDataScope(ctx, "payslip", map[string]any{"employee_id": "emp-2", "company_id": "c1"}); other == c.ownOnly {
				t.Fatalf("a colleague's payslip visible = %v, want %v", other, !c.ownOnly)
			}
			if !PassesDataScope(ctx, "payslip", map[string]any{"employee_id": "emp-1", "company_id": "c1"}) {
				t.Fatal("own payslip must be visible")
			}
		})
	}
	// A user with no employee record sees no payslip.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-9", Role: "cashier", TenantID: "t1", CompanyID: "c1"})
	if PassesDataScope(ctx, "payslip", map[string]any{"employee_id": "", "company_id": "c1"}) {
		t.Fatal("a user without an employee sees no payslip")
	}
	// The filter is sent to Postgres, which refuses a NUL byte in a parameter.
	if owner, _ := ApplyDataScopeToFilters(ctx, "payslip", nil)["employee_id"].(string); owner == "" || strings.ContainsRune(owner, 0) {
		t.Fatalf("the payslip filter of a user without an employee is %q, want text that names no employee", owner)
	}
}

// A cashier sees the till sessions they worked (the session list, the session
// details and the end-of-day report); managers and supervisors see every till.
func TestCashierSessions_OwnUnlessTillOverseer(t *testing.T) {
	cases := []struct {
		role    string
		ownOnly bool
	}{
		{"cashier", true},
		{"sales_rep", true},
		{"supervisor", false},
		{"manager", false},
		{"company_admin", false},
		{"tenant_admin", false},
	}
	for _, c := range cases {
		t.Run(c.role, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", EmployeeID: "emp-1", Role: c.role, TenantID: "t1", CompanyID: "c1"})
			filters := ApplyDataScopeToFilters(ctx, "CashierSession", map[string]any{"status": "closed"})
			if got := filters["cashier_id"] == "emp-1"; got != c.ownOnly {
				t.Fatalf("own-only filter = %v, want %v (%v)", got, c.ownOnly, filters)
			}
			if filters["status"] != "closed" {
				t.Fatalf("the caller's filters must be kept: %v", filters)
			}
			if other := PassesDataScope(ctx, "CashierSession", map[string]any{"cashier_id": "emp-2", "company_id": "c1"}); other == c.ownOnly {
				t.Fatalf("a colleague's session visible = %v, want %v", other, !c.ownOnly)
			}
			if !PassesDataScope(ctx, "CashierSession", map[string]any{"cashier_id": "emp-1", "company_id": "c1"}) {
				t.Fatal("own session must be visible")
			}
		})
	}
}

// Pay, bank and government-id fields show on others' employee records only
// to holders of employeecompensation:view; editing employees does not grant it.
func TestEmployeeCompensation_VisibleToCompensationRights(t *testing.T) {
	record := map[string]any{"id": "emp-2", "user_id": "user-2", "full_name": "Bea", "salary": 9000.0, "bank_account_number": "123"}
	for role, visible := range map[string]bool{"manager": true, "accountant": true, "supervisor": false, "cashier": false} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", EmployeeID: "emp-1", Role: role, TenantID: "t1", CompanyID: "c1"})
		out := StripReadRestrictedFields(ctx, "employee", record)
		if _, ok := out["salary"]; ok != visible {
			t.Errorf("%s sees salary = %v, want %v", role, ok, visible)
		}
		own := StripReadRestrictedFields(ctx, "employee", map[string]any{"id": "emp-1", "salary": 5000.0})
		if _, ok := own["salary"]; !ok {
			t.Errorf("%s must see their own salary", role)
		}
	}
}

// company:view is the navigation grant every staff role holds. It shows the
// company the session is bound to; a cashier listed the profile (legal name,
// tax id, address) of the owner's other companies with it.
func TestCompanyRows_OwnCompanyUnlessEditorOrMultiCompany(t *testing.T) {
	const own, other = "c1", "c2"
	cases := []struct {
		name      string
		role      string
		companies []claims.CompanyClaim
		ownOnly   bool
	}{
		{"cashier", "cashier", nil, true},
		{"till cashier", "pos_cashier", nil, true},
		{"till supervisor", "pos_supervisor", nil, true},
		{"manager", "manager", []claims.CompanyClaim{{ID: own}}, true},
		{"manager with a role in both companies", "manager", []claims.CompanyClaim{{ID: own}, {ID: other}}, false},
		{"company admin", "company_admin", nil, false},
		{"owner at the till", "pos_admin", nil, false},
		{"tenant admin", "tenant_admin", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
				UserID: "user-1", TenantID: "t1", CompanyID: own, Role: c.role, Companies: c.companies,
			})
			ctx = tenant.WithScope(ctx, tenant.Scope{UserID: "user-1", Role: c.role, TenantID: "t1", CompanyID: own})

			filters := ApplyDataScopeToFilters(ctx, "Company", map[string]any{"tenant_id": "t1"})
			if got := filters["id"] == own; got != c.ownOnly {
				t.Fatalf("own-company filter = %v, want %v (%v)", got, c.ownOnly, filters)
			}
			if !PassesDataScope(ctx, "Company", map[string]any{"id": own, "tenant_id": "t1"}) {
				t.Fatal("the session's own company must be readable")
			}
			if visible := PassesDataScope(ctx, "Company", map[string]any{"id": other, "tenant_id": "t1"}); visible == c.ownOnly {
				t.Fatalf("another company readable = %v, want %v", visible, !c.ownOnly)
			}
		})
	}
}

// A list that names company ids keeps naming them: asking for another
// company's id returns nothing, not the caller's own company in its place.
func TestCompanyRows_ClientIDFilterIsNotReplaced(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", Role: "cashier", TenantID: "t1", CompanyID: "c1"})
	none := "00000000-0000-0000-0000-000000000000"
	cases := []struct {
		name   string
		filter any
		want   string
	}{
		{"own id", "c1", "c1"},
		{"own id in a list", map[string]any{"$in": []any{"c1", "c2"}}, "c1"},
		{"another id", "c2", none},
		{"other ids in a list", map[string]any{"$in": []any{"c2", "c3"}}, none},
		{"an operator this rule does not read", map[string]any{"$ne": "c1"}, none},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			filters := ApplyDataScopeToFilters(ctx, "Company", map[string]any{"id": c.filter})
			if filters["id"] != c.want {
				t.Fatalf("id filter = %#v, want %q", filters["id"], c.want)
			}
		})
	}
}

func TestNotifications_RecipientInboxForEveryRole(t *testing.T) {
	for _, role := range []string{"company_admin", "cashier"} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: role, TenantID: "t1", CompanyID: "c1"})
		filters := ApplyDataScopeToFilters(ctx, "Notification", map[string]any{"auth_user_id": "u2"})
		if filters["auth_user_id"] != "u1" {
			t.Fatalf("%s: a notification list is the caller's inbox, got %#v", role, filters)
		}
		if PassesDataScope(ctx, "Notification", map[string]any{"auth_user_id": "u2", "created_by": "u3"}) {
			t.Fatalf("%s: another user's notification must not be readable", role)
		}
		if !PassesDataScope(ctx, "Notification", map[string]any{"auth_user_id": "u2", "created_by": "u1"}) {
			t.Fatalf("%s: the sender's write of a notification for someone else must stand", role)
		}
	}
	automation := tenant.WithScope(context.Background(), tenant.Scope{Role: "automation", TenantID: "t1", CompanyID: "c1"})
	if !PassesDataScope(automation, "Notification", map[string]any{"auth_user_id": "u2", "created_by": ""}) {
		t.Fatal("a run with no user may notify a role")
	}
	if got := ApplyDataScopeToFilters(automation, "Notification", nil)["auth_user_id"]; got != "-no-owner-" {
		t.Fatalf("a caller with no user lists no inbox, got %#v", got)
	}
}
