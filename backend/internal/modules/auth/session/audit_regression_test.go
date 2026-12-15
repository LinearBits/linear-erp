package session

import (
	"context"
	"errors"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type auditRefreshUsers struct {
	authrepo.UserRepository
	user *types.User
}

func (r auditRefreshUsers) FindByIDForAuth(context.Context, string) (*types.User, error) {
	return r.user, nil
}

func TestAuditRefreshRejectsInactiveAndUnverifiedUsers(t *testing.T) {
	no := false
	for _, tc := range []struct {
		name string
		user *types.User
		want error
	}{
		{"inactive", &types.User{ID: "U1", Status: "active", IsActive: &no}, types.ErrUserDeactivated},
		{"unverified", &types.User{ID: "U1", Status: "active", IsVerified: &no}, types.ErrEmailNotVerified},
		{"missing", nil, types.ErrInvalidCredentials},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestService(Deps{Users: auditRefreshUsers{user: tc.user}})
			_, _, err := s.RefreshToken(context.Background(), "U1")
			if !errors.Is(err, tc.want) {
				t.Fatalf("refresh = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAuditSessionSwitchesRejectUnverifiedUsers(t *testing.T) {
	no := false
	user := &types.User{ID: "U1", TenantID: "T1", Status: "active", IsVerified: &no}
	users := &fakeUserRepo{findByID: func(context.Context, string) (*types.User, error) { return user, nil }}
	s := newTestService(Deps{Users: users})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "T1", UserID: "U1"})
	if _, err := s.SwitchActiveRole(ctx, "cashier"); !errors.Is(err, types.ErrEmailNotVerified) {
		t.Fatalf("role switch: %v", err)
	}
	if _, err := s.SwitchCompany(ctx, "C1"); !errors.Is(err, types.ErrEmailNotVerified) {
		t.Fatalf("company switch: %v", err)
	}
	if err := checkSessionUser(context.Background(), &types.User{ID: "legacy", Status: "active"}, s); err != nil {
		t.Fatalf("legacy nil verification should remain eligible: %v", err)
	}
}
