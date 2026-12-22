package users

import (
	"context"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func isInvalid(err error) bool {
	return err != nil && apperr.HTTPStatus(err) < 500 && !apperr.IsForbidden(err) && !apperr.IsNotFound(err)
}

// tillAccounts keeps accounts and the role each holds in company c1.
type tillAccounts struct {
	*fakeUsers
	accounts map[string]*types.User
	deleted  []string
}

func (r *tillAccounts) FindByID(_ context.Context, id string) (*types.User, error) {
	if u, ok := r.accounts[id]; ok {
		return u, nil
	}
	return nil, types.ErrUserNotFound
}

func (r *tillAccounts) Create(_ context.Context, u *types.User) error {
	r.accounts[u.ID] = u
	return nil
}

func (r *tillAccounts) Update(_ context.Context, u *types.User) error {
	r.accounts[u.ID] = u
	return nil
}

func (r *tillAccounts) DeleteIdentity(_ context.Context, u *types.User) error {
	delete(r.accounts, u.ID)
	r.deleted = append(r.deleted, u.ID)
	return nil
}

func (r *tillAccounts) GetRoleForCompany(_ context.Context, userID, companyID string) (*authrepo.ResolvedRoleIdentity, error) {
	if role := r.rolesByUserID[userID]; role != "" && companyID == "c1" {
		return &authrepo.ResolvedRoleIdentity{RoleType: role, CompanyID: "c1"}, nil
	}
	return nil, nil
}

type grantedRoles struct{ granted map[string]string }

func (g *grantedRoles) CheckRolesToGive(_ context.Context, _ string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error) {
	return roles, nil
}

func (g *grantedRoles) EnsureUserRole(_ context.Context, userID, role, _, _ string) error {
	g.granted[userID] = role
	return nil
}

type tillShop struct {
	svc   *Service
	repo  *testutil.MockEntityRepository
	users *tillAccounts
	roles *grantedRoles
	pins  map[string]bool
}

// newTillShop is a shop with a till-only cashier (sara) and supervisor (sami),
// a cashier (karim) and a manager (mona) with ERP accounts, a viewer (emad)
// and somebody with no account at all (nour).
func newTillShop(t *testing.T) *tillShop {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	users := &tillAccounts{
		fakeUsers: &fakeUsers{
			companyTenantIDs:   map[string]string{"c1": "t1"},
			activeCompanyRoles: map[string][]string{},
			rolesByUserID: map[string]string{
				"sara": "cashier", "sami": "supervisor", "karim": "cashier", "mona": "manager", "emad": "viewer",
				"mgr": "manager", "sup": "supervisor", "adm": "company_admin",
			},
		},
		accounts: map[string]*types.User{},
	}
	for id := range users.rolesByUserID {
		users.activeCompanyRoles[id] = []string{"c1"}
		users.accounts[id] = &types.User{ID: id, TenantID: "t1", Status: "active", PosOnly: id == "sara" || id == "sami"}
	}
	for id, role := range map[string]string{"sara": "cashier", "sami": "supervisor", "karim": "cashier", "mona": "manager", "emad": "viewer"} {
		repo.Seed("Employee", map[string]any{
			"id": "e-" + id, "tenant_id": "t1", "company_id": "c1", "user_id": id, "full_name": id, "employment_status": "active",
			"pos_role": role, "pos_pin_hash": "hash", "pos_pin_fingerprint": "fp-" + id, "badge_id": "B-" + id,
			"allowed_register_ids": []string{"r1"},
		})
	}
	repo.Seed("Employee",
		map[string]any{"id": "e-nour", "tenant_id": "t1", "company_id": "c1", "full_name": "Nour", "employment_status": "probation"},
		map[string]any{"id": "e-gone", "tenant_id": "t1", "company_id": "c1", "full_name": "Gone", "employment_status": "terminated"},
		map[string]any{"id": "e-far", "tenant_id": "t1", "company_id": "c2", "full_name": "Far", "employment_status": "active"},
	)
	roles := &grantedRoles{granted: map[string]string{}}
	return &tillShop{
		svc:  newTestService(t, Deps{Users: users, Roles: roles, CRUD: crud.NewCRUDPort(repo)}),
		repo: repo, users: users, roles: roles, pins: map[string]bool{},
	}
}

func (s *tillShop) as(user, role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: user, Role: role})
}

func (s *tillShop) setPIN(_ context.Context, employeeID string) error {
	s.pins[employeeID] = true
	return nil
}

func (s *tillShop) employee(t *testing.T, id string) map[string]any {
	t.Helper()
	row, err := s.repo.Get(context.Background(), "Employee", id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// Somebody already on the staff list gets till access on their own record: no
// second employee is made, and what they may do there follows their account.
func TestCreatePosStaff_ForAnExistingEmployee(t *testing.T) {
	for name, tc := range map[string]struct {
		employee, role string
		wantRole       string
		wantAccount    bool
		refused        func(error) bool
	}{
		"no account gets one for the till":  {employee: "e-nour", role: "supervisor", wantRole: "supervisor", wantAccount: true},
		"viewer is let in as a cashier":     {employee: "e-emad", role: "cashier", wantRole: "cashier"},
		"viewer cannot be ranked here":      {employee: "e-emad", role: "supervisor", refused: isInvalid},
		"cashier account keeps its role":    {employee: "e-karim", role: "cashier", wantRole: "cashier"},
		"a peer's sign-in is out of reach":  {employee: "e-mona", role: "cashier", refused: apperr.IsForbidden},
		"somebody who left":                 {employee: "e-gone", role: "cashier", refused: isInvalid},
		"another company's employee":        {employee: "e-far", role: "cashier", refused: apperr.IsNotFound},
		"a role the caller cannot give out": {employee: "e-nour", role: "manager", refused: apperr.IsForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			shop := newTillShop(t)
			accounts := len(shop.users.accounts)
			out, err := shop.svc.CreatePosStaff(shop.as("mgr", "manager"),
				types.CreatePosStaffRequest{EmployeeID: tc.employee, POSRole: tc.role, BadgeID: "NEW"}, shop.setPIN)
			if tc.refused != nil {
				if !tc.refused(err) || len(shop.pins) != 0 || len(shop.users.accounts) != accounts {
					t.Fatalf("err = %v, PINs = %v, accounts = %d; want a refusal that changes nothing", err, shop.pins, len(shop.users.accounts))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			row := shop.employee(t, tc.employee)
			if out.EmployeeID != tc.employee || !shop.pins[tc.employee] || conv.AsString(row["pos_role"]) != tc.wantRole || conv.AsString(row["badge_id"]) != "NEW" {
				t.Fatalf("result = %+v, employee = %v, PINs = %v", out, row, shop.pins)
			}
			if made := len(shop.users.accounts) - accounts; (made == 1) != tc.wantAccount || out.PosOnly != tc.wantAccount {
				t.Fatalf("accounts made = %d, till only = %t; want an account: %t", made, out.PosOnly, tc.wantAccount)
			}
			if tc.wantAccount && (conv.AsString(row["user_id"]) != out.UserID || shop.roles.granted[out.UserID] != tc.wantRole) {
				t.Fatalf("employee linked to %v, granted %v", row["user_id"], shop.roles.granted)
			}
		})
	}
}

func TestUpdatePosStaff(t *testing.T) {
	str := func(s string) *string { return &s }
	for name, tc := range map[string]struct {
		caller, employee, role string
		wantGrant              string
		refused                func(error) bool
	}{
		"manager promotes a till-only cashier":   {"manager", "e-sara", "supervisor", "supervisor", nil},
		"manager demotes a till-only supervisor": {"manager", "e-sami", "cashier", "cashier", nil},
		"manager cannot make a manager":          {"manager", "e-sara", "manager", "", apperr.IsForbidden},
		"supervisor cannot promote to a peer":    {"supervisor", "e-sara", "supervisor", "", apperr.IsForbidden},
		"supervisor cannot touch a peer":         {"supervisor", "e-sami", "cashier", "", apperr.IsForbidden},
		"an ERP account is ranked under People":  {"manager", "e-karim", "supervisor", "", isInvalid},
		"the same role is no change":             {"manager", "e-karim", "cashier", "", nil},
		"unknown role":                           {"manager", "e-sara", "boss", "", isInvalid},
		"no till access yet":                     {"manager", "e-nour", "cashier", "", isInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			shop := newTillShop(t)
			before := conv.AsString(shop.employee(t, tc.employee)["pos_role"])
			_, err := shop.svc.UpdatePosStaff(shop.as("caller", tc.caller), types.UpdatePosStaffRequest{EmployeeID: tc.employee, POSRole: str(tc.role)})
			got := conv.AsString(shop.employee(t, tc.employee)["pos_role"])
			if tc.refused != nil {
				if !tc.refused(err) || got != before || len(shop.roles.granted) != 0 {
					t.Fatalf("err = %v, till role %q -> %q, granted %v; want a refusal that changes nothing", err, before, got, shop.roles.granted)
				}
				return
			}
			if err != nil || got != tc.role {
				t.Fatalf("err = %v, till role = %q, want %q", err, got, tc.role)
			}
			if tc.wantGrant != "" && shop.roles.granted[conv.AsString(shop.employee(t, tc.employee)["user_id"])] != tc.wantGrant {
				t.Fatalf("account roles granted = %v, want %s", shop.roles.granted, tc.wantGrant)
			}
		})
	}

	shop := newTillShop(t)
	registers := []string{"r2", " r2 ", ""}
	if _, err := shop.svc.UpdatePosStaff(shop.as("mgr", "manager"), types.UpdatePosStaffRequest{EmployeeID: "e-karim", BadgeID: str(" "), AllowedRegisterIDs: &registers}); err != nil {
		t.Fatal(err)
	}
	row := shop.employee(t, "e-karim")
	if list, _ := row["allowed_register_ids"].([]string); row["badge_id"] != nil || len(list) != 1 || list[0] != "r2" || conv.AsString(row["pos_role"]) != "cashier" {
		t.Fatalf("after clearing the badge and moving register: %v", row)
	}
}

// Removing till access leaves the person on the staff list with nothing to
// sign in with; a till-only account goes, an ERP one stays.
func TestRemovePosStaff(t *testing.T) {
	for name, tc := range map[string]struct {
		employee, wantRole string
		deleted            bool
	}{
		"till-only":     {"e-sara", "", true},
		"ERP cashier":   {"e-karim", "cashier", false},
		"viewer let in": {"e-emad", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			shop := newTillShop(t)
			if err := shop.svc.RemovePosStaff(shop.as("mgr", "manager"), types.RemovePosStaffRequest{EmployeeID: tc.employee}); err != nil {
				t.Fatal(err)
			}
			row := shop.employee(t, tc.employee)
			for _, field := range []string{"pos_pin_hash", "pos_pin_fingerprint", "badge_id"} {
				if row[field] != nil {
					t.Errorf("%s was kept: %v", field, row[field])
				}
			}
			if got := conv.AsString(row["pos_role"]); got != tc.wantRole || conv.AsString(row["employment_status"]) != "active" {
				t.Errorf("till role = %q, want %q; employee = %v", got, tc.wantRole, row)
			}
			if (len(shop.users.deleted) == 1) != tc.deleted {
				t.Errorf("accounts deleted = %v, want one: %t", shop.users.deleted, tc.deleted)
			}
		})
	}
	shop := newTillShop(t)
	if err := shop.svc.RemovePosStaff(shop.as("mgr", "manager"), types.RemovePosStaffRequest{EmployeeID: "e-mona"}); !apperr.IsForbidden(err) {
		t.Fatalf("a peer: err = %v, want forbidden", err)
	}
}
