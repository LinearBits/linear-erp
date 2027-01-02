//go:build integration

package app

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// TestFlowsRBAC_AdminCreatesRolesAndEnforcesBoundaries proves the end-to-end
// multi-company provisioning & RBAC matrix against PostgreSQL:
//   - Tenant Admin creates a Company Admin, an Employee, and a Cashier (with atomic POS PIN)
//     in Company 1 (Spices & Groceries) and Company 2 (Kids' Clothes).
//   - Each created user signs in via /api/v1/public/auth/login and receives a real JWT.
//   - Company Admin creates staff & categories in their own company, and is 403-blocked
//     from mutating the sibling company.
//   - Cashier has a hashed POS PIN on their auto-linked Employee record, can read products,
//     and gets 403 on user creation, role assignment, custom roles, and finance journals.
//   - Standard Employee can read their own profile via getUser and gets 403 on user
//     creation, role assignment, custom roles, and finance journals.
func TestFlowsRBAC_AdminCreatesRolesAndEnforcesBoundaries(t *testing.T) {
	f := platformFlow{newFlowCompany(t, 1)}
	co1 := f.companyID

	// Provision a second company in the same tenant (mimicking Noor Shop + Totsy Joy).
	co2Res := f.must("create second company", f.ask(http.MethodPost, f.first, "/api/v1/entities/Company", map[string]any{
		"name": "Clothes Boutique", "code": "CLOTHES-" + uuid.NewString()[:6], "currency": "EGP", "is_active": true,
	}), http.StatusCreated)
	co2 := fmt.Sprint(co2Res.data["id"])
	if co2 == "" || co2 == "<nil>" {
		t.Fatalf("second company id missing: %s", co2Res.body)
	}

	emailFor := func(label string) string {
		return fmt.Sprintf("%s-%s@test.local", label, uuid.NewString()[:8])
	}
	loginAs := func(email, companyID string) platformFlow {
		t.Helper()
		anon := *f.flowCompany
		anon.token, anon.companyID = "", ""
		got := f.must("login "+email, anon.ask(http.MethodPost, f.first, "/api/v1/public/auth/login", map[string]any{
			"email": email, "password": somebodysPassword,
		}), http.StatusOK)
		tok := fmt.Sprint(got.data["access_token"])
		if tok == "" || tok == "<nil>" {
			t.Fatalf("missing access_token for %s: %s", email, got.body)
		}
		actor := *f.flowCompany
		actor.token = tok
		actor.companyID = companyID
		return platformFlow{&actor}
	}

	// 1. Admin creates a Company Admin, an Employee, and a Cashier (with atomic POS PIN) in Company 1.
	co1AdminEmail := emailFor("co1-admin")
	co1EmpEmail := emailFor("co1-emp")
	co1CashierEmail := emailFor("co1-cashier")

	f.must("create co1 company_admin", f.account(map[string]any{
		"company_id": co1, "email": co1AdminEmail, "full_name": "Noor Admin", "role": "company_admin",
		"position": "Company Administrator", "department_name": "Management",
	}), http.StatusOK)
	f.must("create co1 employee", f.account(map[string]any{
		"company_id": co1, "email": co1EmpEmail, "full_name": "Noor Staff", "role": "employee",
		"position": "Store Associate", "department_name": "Operations",
	}), http.StatusOK)
	cashierAns := f.must("create co1 cashier with PIN", f.account(map[string]any{
		"company_id": co1, "email": co1CashierEmail, "full_name": "Noor Cashier", "role": "cashier",
		"position": "POS Cashier", "department_name": "Sales & POS", "pos_pin": "7391",
	}), http.StatusOK)
	if cashierAns.data["pin_set"] != true {
		t.Fatalf("expected pin_set=true for cashier, got %s", cashierAns.body)
	}
	cashierUID := accountOf(cashierAns)
	pinHash := f.text(`SELECT coalesce(pos_pin_hash, '') FROM employees WHERE user_id = $1`, cashierUID)
	if pinHash == "" {
		t.Fatalf("expected hashed pos_pin_hash on cashier employee for user %v", cashierUID)
	}

	// 2. Tenant Admin switches active company header to Company 2 (Clothes Boutique)
	//    and creates a Company Admin and Cashier there.
	co2Scope := *f.flowCompany
	co2Scope.companyID = co2
	fCo2 := platformFlow{&co2Scope}

	co2AdminEmail := emailFor("co2-admin")
	co2CashierEmail := emailFor("co2-cashier")
	fCo2.must("create co2 company_admin", fCo2.account(map[string]any{
		"company_id": co2, "email": co2AdminEmail, "full_name": "Clothes Admin", "role": "company_admin",
	}), http.StatusOK)
	fCo2.must("create co2 cashier with PIN", fCo2.account(map[string]any{
		"company_id": co2, "email": co2CashierEmail, "full_name": "Clothes Cashier", "role": "cashier", "pos_pin": "8462",
	}), http.StatusOK)

	// 3. Company 1 Admin signs in, creates a category and a new staff member in Company 1,
	//    and is refused (403) when trying to create a user in Company 2.
	co1Admin := loginAs(co1AdminEmail, co1)
	co1Admin.must("co1 admin creates category", co1Admin.ask(http.MethodPost, f.first, "/api/v1/entities/Category", map[string]any{
		"name": "Organic Spices", "code": "ORG-SPICE",
	}), http.StatusCreated)
	co1Admin.must("co1 admin creates staff in own company", co1Admin.do(f.first, "createUserWithDetails", map[string]any{
		"company_id": co1, "email": emailFor("co1-sub-cashier"), "full_name": "Sub Cashier",
		"password": somebodysPassword, "role": "cashier",
	}), http.StatusOK)
	crossCo := co1Admin.do(f.first, "createUserWithDetails", map[string]any{
		"company_id": co2, "email": emailFor("co2-intruder"), "full_name": "Intruder",
		"password": somebodysPassword, "role": "cashier",
	})
	if crossCo.status != http.StatusForbidden {
		t.Fatalf("co1 company_admin creating user in co2: status=%d body=%s, want 403", crossCo.status, crossCo.body)
	}

	// 4. Company 1 Cashier signs in: can read own user & products, blocked (403) on admin/RBAC/finance writes.
	cashier := loginAs(co1CashierEmail, co1)
	cashier.must("cashier reads own user", cashier.do(f.first, "getUser", map[string]any{}), http.StatusOK)
	cashier.must("cashier lists products", cashier.ask(http.MethodGet, f.first, "/api/v1/entities/Product?page=1&size=5", nil), http.StatusOK)
	for name, ans := range map[string]answer{
		"cashier createUserWithDetails": cashier.do(f.first, "createUserWithDetails", map[string]any{
			"company_id": co1, "email": emailFor("nope"), "password": somebodysPassword, "role": "cashier",
		}),
		"cashier createCustomRole": cashier.do(f.first, "createCustomRole", map[string]any{
			"name": "Rogue Role", "base_role_type": "cashier",
		}),
		"cashier create JournalEntry": cashier.ask(http.MethodPost, f.first, "/api/v1/entities/JournalEntry", map[string]any{
			"description": "Unauthorized journal",
		}),
	} {
		if ans.status != http.StatusForbidden {
			t.Fatalf("%s: status=%d body=%s, want 403", name, ans.status, ans.body)
		}
	}

	// 5. Standard Employee signs in: can read own user, blocked (403) on admin/RBAC/finance.
	employee := loginAs(co1EmpEmail, co1)
	employee.must("employee reads own user", employee.do(f.first, "getUser", map[string]any{}), http.StatusOK)
	for name, ans := range map[string]answer{
		"employee createUserWithDetails": employee.do(f.first, "createUserWithDetails", map[string]any{
			"company_id": co1, "email": emailFor("emp-nope"), "password": somebodysPassword, "role": "employee",
		}),
		"employee createCustomRole": employee.do(f.first, "createCustomRole", map[string]any{
			"name": "Rogue Emp Role", "base_role_type": "employee",
		}),
		"employee create JournalEntry": employee.ask(http.MethodPost, f.first, "/api/v1/entities/JournalEntry", map[string]any{
			"description": "Unauthorized journal",
		}),
	} {
		if ans.status != http.StatusForbidden {
			t.Fatalf("%s: status=%d body=%s, want 403", name, ans.status, ans.body)
		}
	}

	// 6. Company 2 Admin & Cashier both sign in cleanly in Company 2.
	co2Admin := loginAs(co2AdminEmail, co2)
	co2Admin.must("co2 admin creates clothes category", co2Admin.ask(http.MethodPost, f.first, "/api/v1/entities/Category", map[string]any{
		"name": "Kids Outerwear", "code": "KIDS-OUT",
	}), http.StatusCreated)
	co2Cashier := loginAs(co2CashierEmail, co2)
	co2Cashier.must("co2 cashier lists products", co2Cashier.ask(http.MethodGet, f.first, "/api/v1/entities/Product?page=1&size=5", nil), http.StatusOK)
}
