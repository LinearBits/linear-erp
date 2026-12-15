package repository

import (
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestValidateUserRoleAssignment_Hierarchy(t *testing.T) {
	scope := tenant.Scope{Role: "manager", CompanyID: "c1"}
	err := validateUserRoleAssignment(scope, nil)
	if err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("expected validation error for nil payload, got %v", err)
	}
	err = validateUserRoleAssignment(scope, map[string]any{"role_type": "company_admin"})
	if err == nil || !apperr.IsForbidden(err) {
		t.Fatalf("expected hierarchy forbidden, got %v", err)
	}
	if err := validateUserRoleAssignment(scope, map[string]any{"role_type": "cashier"}); err != nil {
		t.Fatalf("manager assigning cashier should pass: %v", err)
	}
}

func TestValidateUserRoleAssignment_EnforcesCompanyBoundary(t *testing.T) {
	companyAdmin := tenant.Scope{Role: "company_admin", TenantID: "t1", CompanyID: "c1"}
	payload := map[string]any{"role_type": "cashier", "company_id": "c2"}
	if err := validateUserRoleAssignment(companyAdmin, payload); err == nil || !apperr.IsForbidden(err) {
		t.Fatalf("expected cross-company assignment to be forbidden, got %v", err)
	}

	payload = map[string]any{"role_type": "cashier"}
	if err := validateUserRoleAssignment(companyAdmin, payload); err != nil {
		t.Fatalf("same-company default should pass: %v", err)
	}
	if payload["company_id"] != "c1" {
		t.Fatalf("company_id=%v, want caller company", payload["company_id"])
	}

	tenantAdmin := tenant.Scope{Role: "tenant_admin", TenantID: "t1", CompanyID: "c1"}
	if err := validateUserRoleAssignment(tenantAdmin, map[string]any{
		"role_type": "cashier", "company_id": "c2",
	}); err != nil {
		t.Fatalf("tenant admin cross-company assignment should pass: %v", err)
	}
}

func TestValidateUserRoleRowCompanyScope(t *testing.T) {
	row := map[string]any{"id": "ur-1", "company_id": "c2"}
	if err := validateUserRoleRowCompanyScope(tenant.Scope{Role: "company_admin", CompanyID: "c1"}, row); err == nil {
		t.Fatal("expected company admin cross-company mutation to be hidden")
	}
	if err := validateUserRoleRowCompanyScope(tenant.Scope{Role: "company_admin", CompanyID: "c2"}, row); err != nil {
		t.Fatalf("same-company mutation should pass: %v", err)
	}
	if err := validateUserRoleRowCompanyScope(tenant.Scope{Role: "tenant_admin", CompanyID: "c1"}, row); err != nil {
		t.Fatalf("tenant admin cross-company mutation should pass: %v", err)
	}
	if err := validateUserRoleRowCompanyScope(tenant.Scope{Role: "platform_admin", CompanyID: "c1"}, row); err != nil {
		t.Fatalf("platform admin cross-company mutation in an explicit tenant should pass: %v", err)
	}
}

func TestValidateExistingUserRoleMutationPrivilege(t *testing.T) {
	cases := []struct {
		name  string
		scope tenant.Scope
		row   map[string]any
		allow bool
	}{
		{name: "manager lower", scope: tenant.Scope{Role: "manager"}, row: map[string]any{"role_type": "cashier"}, allow: true},
		{name: "manager equal", scope: tenant.Scope{Role: "manager"}, row: map[string]any{"role_type": "manager"}},
		{name: "manager higher", scope: tenant.Scope{Role: "manager"}, row: map[string]any{"role_type": "company_admin"}},
		{name: "tenant admin lower", scope: tenant.Scope{Role: "tenant_admin"}, row: map[string]any{"role_type": "company_admin"}, allow: true},
		{name: "tenant admin equal", scope: tenant.Scope{Role: "tenant_admin"}, row: map[string]any{"role_type": "tenant_admin"}},
		{name: "custom base fallback", scope: tenant.Scope{Role: "manager"}, row: map[string]any{"base_role_type": "manager"}},
		{name: "unknown fails closed", scope: tenant.Scope{Role: "tenant_admin"}, row: map[string]any{"role_type": "invented_role"}},
		{name: "platform cleanup unknown", scope: tenant.Scope{Role: "platform_admin"}, row: map[string]any{"role_type": "invented_role"}, allow: true},
		{name: "setup bootstrap", scope: tenant.Scope{Role: "setup_admin"}, row: map[string]any{"role_type": "tenant_admin"}, allow: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateExistingUserRoleMutationPrivilege(tc.scope, tc.row)
			if tc.allow && err != nil {
				t.Fatalf("expected allowed mutation: %v", err)
			}
			if !tc.allow && (err == nil || !apperr.IsForbidden(err)) {
				t.Fatalf("expected forbidden mutation, got %v", err)
			}
		})
	}
}

func TestValidateUserRoleAssignment_HighPrivilegeActivation(t *testing.T) {
	scope := tenant.Scope{Role: "tenant_admin"}
	err := validateUserRoleAssignment(scope, map[string]any{
		"role_type": "tenant_admin",
		"status":    "active",
	})
	if err == nil || !apperr.IsForbidden(err) {
		t.Fatalf("expected high-privilege activation block, got %v", err)
	}
	err = validateUserRoleAssignment(scope, map[string]any{
		"role_type": "company_admin",
		"status":    "pending",
	})
	if err != nil {
		t.Fatalf("pending high-privilege assignment should pass: %v", err)
	}
}

func TestInjectIncludeArchived(t *testing.T) {
	in := map[string]any{"status": "active"}
	same := injectIncludeArchived(in, false)
	if same == nil || same["status"] != "active" || len(same) != 1 {
		t.Fatalf("false should return equivalent map: %#v", same)
	}
	delete(same, "status")
	if in["status"] != "active" {
		t.Fatalf("the caller's filters must not be shared: %#v", in)
	}
	out := injectIncludeArchived(in, true)
	if out["include_archived"] != true || out["status"] != "active" {
		t.Fatalf("got %#v", out)
	}
}
