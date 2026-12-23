package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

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
		{FullName: "new hire", UserID: "u-new", EmploymentStatus: "probation"},
		{FullName: "on leave", UserID: "u-leave", EmploymentStatus: "on_leave"},
		{FullName: "gone", UserID: "u-gone", EmploymentStatus: "terminated"},
	}
	posUsers := map[string]bool{"u-cashier": true, "u-new": true, "u-leave": true, "u-gone": true}
	got := filterPosLoginEmployees(employees, func(userID string) bool { return posUsers[userID] })

	ids := make([]string, 0, len(got))
	for _, e := range got {
		ids = append(ids, e.FullName)
	}
	if !slices.Equal(ids, []string{"owner", "cashier", "new hire"}) {
		t.Fatalf("till staff = %v, want [owner cashier new hire]", ids)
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

// companyRoleUsers answers each user's roles in the company, comma separated.
type companyRoleUsers struct {
	plugincaps.UserLookupPort
	roles    map[string]string
	tillOnly map[string]bool
}

func (u companyRoleUsers) FindByID(_ context.Context, id string) (map[string]any, error) {
	return map[string]any{"id": id, "pos_only": u.tillOnly[id]}, nil
}

func (u companyRoleUsers) GetRolesForCompany(_ context.Context, userID, _ string) ([]plugincaps.CompanyRole, error) {
	var held []plugincaps.CompanyRole
	for _, role := range strings.Split(u.roles[userID], ",") {
		if role != "" {
			held = append(held, plugincaps.CompanyRole{RoleType: role})
		}
	}
	return held, nil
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

// The role shown is the one the till acts on: the account's. A till role left
// on the HR record from before a demotion neither lists somebody as an approver
// nor ranks a viewer who was only let in to sell.
func TestGetPosUsersShowsTheRoleTheTillActsOn(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-owner", Role: "admin"})
	repo := testutil.NewMockEntityRepository()
	for id, stored := range map[string]string{"demoted": "manager", "viewer": "supervisor", "owner": "tenant_admin", "sara": "cashier"} {
		repo.Seed("Employee", map[string]any{
			"id": "emp-" + id, "user_id": id, "full_name": id, "tenant_id": "t1", "company_id": "c1", "employment_status": "active", "pos_role": stored,
		})
	}
	svc := withPOSRoleUsers(newPOSTestService(repo), "demoted", "owner")
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapUserLookup, plugincaps.UserLookupPort(companyRoleUsers{
		roles:    map[string]string{"demoted": "cashier", "viewer": "viewer", "sara": "cashier"},
		tillOnly: map[string]bool{"sara": true},
	}))
	svc.(*DefaultService).userRoles = pluginkit.NewPort(registry, pluginkit.UserLookupCapability)

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// The owner's role covers the whole workspace, so the company has none.
	want := map[string]string{"demoted": "cashier", "viewer": "cashier", "owner": "tenant_admin", "sara": "cashier"}
	for _, e := range out.Items {
		if e.POSRole != want[e.UserID] || e.TillOnly != (e.UserID == "sara") {
			t.Errorf("%s = %q, till only %t; want %q", e.UserID, e.POSRole, e.TillOnly, want[e.UserID])
		}
		delete(want, e.UserID)
	}
	if len(want) != 0 {
		t.Errorf("missing from the list: %v", want)
	}
}

// tillStaffPINs answers HR's till staff port with a PIN hash per employee.
type tillStaffPINs map[string]string

func (p tillStaffPINs) TillStaff(context.Context, plugincaps.TillStaffQuery) ([]plugincaps.TillStaffRecord, error) {
	out := make([]plugincaps.TillStaffRecord, 0, len(p))
	for id, hash := range p {
		seen := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
		out = append(out, plugincaps.TillStaffRecord{ID: id, PINHash: hash, BadgeID: "B-" + id, LastPOSLoginAt: &seen, AllowedRegisterIDs: []string{"r1"}})
	}
	return out, nil
}

func (tillStaffPINs) UserIDByBadge(context.Context, string, string, string) (string, error) {
	return "", nil
}

func (tillStaffPINs) UserIDByPINFingerprint(context.Context, string, string, []string) (string, error) {
	return "", nil
}

func (tillStaffPINs) RecordTillSignIn(context.Context, string, string) error { return nil }

// The till learns who set a PIN (who can approve there), never the hash. A
// colleague's contact details, badge and HR notes go only to someone who may
// read employees.
func TestGetPosUsersSaysWhoHasAPINAndKeepsHRDetailsPrivate(t *testing.T) {
	seed := func() Service {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Employee", map[string]any{
			"id": "emp-mona", "user_id": "u-mona", "full_name": "Mona", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
			"pos_role": "manager", "email": "mona@shop.example", "phone": "010", "notes": "review due", "salary": 900.0,
		})
		repo.Seed("Employee", map[string]any{
			"id": "emp-samir", "user_id": "u-samir", "full_name": "Samir", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
			"pos_role": "supervisor", "email": "samir@shop.example",
		})
		svc := withPOSRoleUsers(newPOSTestService(repo))
		svc.(*DefaultService).deps.Registry.Register(plugincaps.CapHRTillStaff, tillStaffPINs{"emp-mona": "$2a$hash", "emp-samir": ""})
		return svc
	}
	list := func(role string) map[string]types.Employee {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-reader", Role: role})
		out, err := seed().GetPosUsers(ctx, types.GetPosUsersRequest{})
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		raw, err := json.Marshal(out)
		if err != nil || strings.Contains(string(raw), "$2a$hash") {
			t.Fatalf("%s: the PIN hash left the server (%v)", role, err)
		}
		byID := map[string]types.Employee{}
		for _, e := range out.Items {
			byID[e.ID] = e
		}
		return byID
	}
	for _, role := range []string{"cashier", "admin"} {
		got := list(role)
		if !got["emp-mona"].HasPIN || got["emp-samir"].HasPIN || got["emp-mona"].Salary != 0 {
			t.Errorf("%s reads %+v", role, got)
		}
	}
	if m := list("cashier")["emp-mona"]; m.Email != "" || m.Phone != "" || m.BadgeID != "" || m.Notes != "" || m.LastPosLoginAt != nil {
		t.Errorf("a cashier reads a colleague's HR details: %+v", m)
	}
	if m := list("admin")["emp-mona"]; m.Email != "mona@shop.example" || m.BadgeID != "B-emp-mona" || m.LastPosLoginAt == nil || len(m.AllowedRegisterIDs) != 1 {
		t.Errorf("an admin does not read the staff record: %+v", m)
	}
}
