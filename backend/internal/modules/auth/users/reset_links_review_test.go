package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// writableAccountRepo is accountRepo that also stores updates.
type writableAccountRepo struct{ *accountRepo }

func (r *writableAccountRepo) Update(_ context.Context, u *types.User) error {
	cp := *u
	r.accounts[u.ID] = &cp
	return nil
}

func (r *writableAccountRepo) UpdatePassword(context.Context, *types.User) error { return nil }

func (r *writableAccountRepo) FindByEmail(context.Context, string) (*types.User, error) {
	return nil, types.ErrUserNotFound
}

// An administrator setting a password or changing the sign-in email ends the
// reset links already sent: one sent to the old address must not set the
// password again afterwards.
func TestUpdateUser_CredentialChangeRevokesResetLinks(t *testing.T) {
	repo := &writableAccountRepo{&accountRepo{
		fakeUsers: &fakeUsers{rolesByUserID: map[string]string{"owner": "tenant_admin", "cashier": "cashier"}},
		accounts: map[string]*types.User{
			"owner":   {ID: "owner", TenantID: "t1", Email: "owner@example.com", Status: "active"},
			"cashier": {ID: "cashier", TenantID: "t1", Email: "cashier@example.com", Status: "active"},
		},
		otherAdmins: true,
	}}
	verifier := &fakeVerifier{}
	svc := newTestService(t, Deps{Users: repo, Verifier: verifier})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "owner", Role: "tenant_admin"})

	if _, err := svc.UpdateUser(ctx, "cashier", types.UpdateUserRequest{FullName: "Renamed"}); err != nil {
		t.Fatalf("profile edit: %v", err)
	}
	if len(verifier.revokedLinks) != 0 {
		t.Fatalf("a profile edit revoked reset links: %v", verifier.revokedLinks)
	}
	if _, err := svc.UpdateUser(ctx, "cashier", types.UpdateUserRequest{Password: "Brand-New-Pass-9!"}); err != nil {
		t.Fatalf("set password: %v", err)
	}
	if _, err := svc.UpdateUser(ctx, "cashier", types.UpdateUserRequest{Email: "new-cashier@example.com"}); err != nil {
		t.Fatalf("change email: %v", err)
	}
	if got := verifier.revokedLinks; len(got) != 2 || got[0] != "cashier" || got[1] != "cashier" {
		t.Fatalf("revoked links = %v, want the cashier's twice", got)
	}
}
