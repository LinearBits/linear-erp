package service

import (
	"context"
	"testing"

	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// inviterAuth resolves each inviter to their current role in the company
// (none when absent from roles); noInvite lists roles without
// invitation:create.
type inviterAuth struct {
	plugincaps.AuthorizationPort
	roles    map[string]string
	noInvite map[string]bool
}

func (a *inviterAuth) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	role, ok := a.roles[req.UserID]
	if !ok {
		return nil, apperr.Forbidden("user has no active role in this tenant/company")
	}
	return tenant.WithScope(ctx, tenant.Scope{UserID: req.UserID, TenantID: req.TenantID, CompanyID: req.CompanyID, Role: role}), nil
}

func (a *inviterAuth) CheckPermission(ctx context.Context, resource, action string) error {
	if resource != "invitation" || action != plugincaps.ActionCreate || a.noInvite[tenant.FromContext(ctx).Role] {
		return apperr.Forbidden("no")
	}
	return nil
}

func (a *inviterAuth) AuthorityRole(ctx context.Context, _ string, _ ...string) string {
	return tenant.FromContext(ctx).Role
}

func TestAcceptInvitation_RechecksInviter(t *testing.T) {
	cases := []struct {
		name   string
		auth   plugincaps.AuthorizationPort
		inv    func(*invtypes.Invitation)
		refuse bool
	}{
		{name: "inviter still outranks the role", auth: &inviterAuth{roles: map[string]string{"admin": "company_admin"}}},
		{name: "inviter demoted to the invited role", auth: &inviterAuth{roles: map[string]string{"admin": "cashier"}}, refuse: true},
		{name: "inviter demoted below a manager invite", auth: &inviterAuth{roles: map[string]string{"admin": "cashier"}},
			inv: func(i *invtypes.Invitation) { i.Role = "manager" }, refuse: true},
		{name: "inviter removed from the company", auth: &inviterAuth{roles: map[string]string{}}, refuse: true},
		{name: "inviter lost the invite permission", auth: &inviterAuth{roles: map[string]string{"admin": "company_admin"}, noInvite: map[string]bool{"company_admin": true}}, refuse: true},
		{name: "no way to resolve the inviter", auth: nil, refuse: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			inv := pendingInvitation("new@example.com")
			if tc.inv != nil {
				tc.inv(inv)
			}
			repo.byToken["tok"] = inv
			users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
			svc := newTestService(repo, users, nil).WithInviterAuthorization(tc.auth)

			check, err := svc.ValidateInvitationToken(context.Background(), "tok")
			if err != nil {
				t.Fatal(err)
			}
			_, err = svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "NewPass1234!"})
			if tc.refuse {
				if check.Valid || err == nil || len(repo.accepted) != 0 || len(users.created) != 0 {
					t.Fatalf("valid=%v err=%v accepted=%v created=%d, want refused", check.Valid, err, repo.accepted, len(users.created))
				}
				return
			}
			if !check.Valid || err != nil || len(repo.accepted) != 1 {
				t.Fatalf("valid=%v err=%v accepted=%v, want accepted", check.Valid, err, repo.accepted)
			}
		})
	}
}

// Who sends an invitation again stands behind it: its first inviter may have
// left since.
func TestResendInvitation_ByAnotherAdminCanBeAccepted(t *testing.T) {
	repo := newFakeRepo()
	inv := pendingInvitation("new@example.com")
	inv.InvitedBy = "left"
	repo.byToken["tok"] = inv
	svc := newTestService(repo, &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}, nil).
		WithInviterAuthorization(&inviterAuth{roles: map[string]string{"admin": "company_admin"}})
	sent, err := svc.ResendInvitation(adminCtx(), "inv-1", "co-1")
	if err != nil {
		t.Fatal(err)
	}
	check, err := svc.ValidateInvitationToken(context.Background(), sent.Token)
	if err != nil || !check.Valid {
		t.Fatalf("resent invitation: %+v err=%v, want valid", check, err)
	}
}

func TestDeleteInvitation_RequiresRankAboveTheRole(t *testing.T) {
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	ctxFor := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-b", UserID: "u", Role: role})
	}
	cases := []struct {
		caller, role string
		allowed      bool
	}{
		{caller: "company_admin", role: "cashier", allowed: true},
		{caller: "tenant_admin", role: "company_admin", allowed: true},
		{caller: "company_admin", role: "company_admin"},
		{caller: "cashier", role: "manager"},
		{caller: "cashier", role: "member", allowed: true},
	}
	for _, tc := range cases {
		repo := newFakeRepo()
		inv := pendingInvitation("new@example.com")
		inv.Role = tc.role
		repo.byToken["tok"] = inv
		err := newTestService(repo, users, nil).WithInviterAuthorization(&inviterAuth{}).DeleteInvitation(ctxFor(tc.caller), "inv-1", "co-1")
		if tc.allowed != (err == nil) {
			t.Errorf("%s revoking a %s invitation: err = %v, allowed = %v", tc.caller, tc.role, err, tc.allowed)
		}
		if !tc.allowed && !apperr.IsForbidden(err) {
			t.Errorf("%s revoking a %s invitation: err = %v, want forbidden", tc.caller, tc.role, err)
		}
	}
	// Missing authorization port must fail closed for ranked invitations.
	repo := newFakeRepo()
	ranked := pendingInvitation("new@example.com")
	ranked.Role = "cashier"
	repo.byToken["tok"] = ranked
	if err := newTestService(repo, users, nil).WithInviterAuthorization(nil).DeleteInvitation(ctxFor("company_admin"), "inv-1", "co-1"); !apperr.IsForbidden(err) {
		t.Errorf("without authorization port: err = %v, want forbidden", err)
	}
	if err := newTestService(newFakeRepo(), users, nil).DeleteInvitation(ctxFor("company_admin"), "missing", "co-1"); apperr.HTTPStatus(err) != 404 {
		t.Errorf("unknown invitation: err = %v, want not found", err)
	}
}
