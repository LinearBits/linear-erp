package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// posRoleUsers judges a named user's POS access by that user's own role, as the
// auth module's port does (the test authorizer only judges the caller's): only
// the listed users hold a role granting POS.
type posRoleUsers struct {
	plugincaps.AuthorizationPort
	allowed map[string]bool
}

func (a posRoleUsers) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if req.UserID != "" {
		return plugincaps.AuthorizeResult{Allowed: a.allowed[req.UserID]}
	}
	return a.AuthorizationPort.Authorize(ctx, req)
}

func withPOSRoleUsers(svc Service, userIDs ...string) Service {
	d := svc.(*DefaultService)
	allowed := map[string]bool{}
	for _, id := range userIDs {
		allowed[id] = true
	}
	d.authz = posRoleUsers{AuthorizationPort: d.authz, allowed: allowed}
	return svc
}

func TestFilterPosLoginEmployeesIncludesLinkedUsersWithPOSRole(t *testing.T) {
	employees := []types.Employee{
		{FullName: "owner", UserID: "u-owner", POSRole: "tenant_admin", EmploymentStatus: "active"},
		{FullName: "cashier", UserID: "u-cashier", EmploymentStatus: "active"},
		{FullName: "baker", UserID: "u-baker", EmploymentStatus: "active"},
		{FullName: "clerk", EmploymentStatus: "active"},
		{FullName: "gone", UserID: "u-gone", EmploymentStatus: "terminated"},
	}
	posUsers := map[string]bool{"u-cashier": true, "u-gone": true}
	got := filterPosLoginEmployees(employees, func(userID string) bool { return posUsers[userID] })

	ids := make([]string, 0, len(got))
	for _, e := range got {
		ids = append(ids, e.FullName)
	}
	if len(ids) != 2 || ids[0] != "owner" || ids[1] != "cashier" {
		t.Fatalf("till staff = %v, want [owner cashier]", ids)
	}
}

// A cashier whose role is assigned per company on her account (no HR pos_role)
// is on the till's sign-in list.
func TestGetPosUsersListsCashierByAccountRole(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-owner", Role: "admin"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-mona", "user_id": "u-mona", "full_name": "Mona", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
	})
	repo.Seed("Employee", map[string]any{
		"id": "emp-baker", "user_id": "u-baker", "full_name": "Baker", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
	})
	svc := withPOSRoleUsers(newPOSTestService(repo), "u-mona")

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 1 || out.Items[0].UserID != "u-mona" {
		t.Fatalf("till staff = %+v, want only Mona", out.Items)
	}
}

// companyRoleUsers answers each user's role in the company.
type companyRoleUsers struct {
	plugincaps.UserLookupPort
	roles map[string]string
}

func (u companyRoleUsers) GetRoleForCompany(_ context.Context, userID, _ string) (string, error) {
	return u.roles[userID], nil
}

// An invited manager (role on the account, none on the HR record) is listed
// with that role, so the till offers her as an approver; the cashier stays a
// cashier.
func TestGetPosUsersCarriesAccountRole(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-owner", Role: "admin"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-mona", "user_id": "u-mona", "full_name": "Mona", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
	})
	repo.Seed("Employee", map[string]any{
		"id": "emp-karim", "user_id": "u-karim", "full_name": "Karim", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
	})
	svc := withPOSRoleUsers(newPOSTestService(repo), "u-mona", "u-karim")
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapUserLookup, plugincaps.UserLookupPort(companyRoleUsers{roles: map[string]string{"u-mona": "manager", "u-karim": "cashier"}}))
	svc.(*DefaultService).userRoles = pluginkit.NewPort(registry, pluginkit.UserLookupCapability)

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	roles := map[string]string{}
	for _, e := range out.Items {
		roles[e.UserID] = e.POSRole
	}
	if roles["u-mona"] != "manager" || roles["u-karim"] != "cashier" {
		t.Fatalf("till roles = %v, want Mona manager and Karim cashier", roles)
	}
}
