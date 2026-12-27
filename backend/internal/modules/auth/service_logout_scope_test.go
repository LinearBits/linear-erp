package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type logoutTokenRecorder struct {
	*platformauth.JWTManager
	revokedUser    string
	revokedSession string
}

func (r *logoutTokenRecorder) RevokeUserTokens(_ context.Context, userID string) error {
	r.revokedUser = userID
	return nil
}

func (r *logoutTokenRecorder) RevokeSession(_ context.Context, sessionID string) error {
	r.revokedSession = sessionID
	return nil
}

func TestLogout_UnscopedAccountsRevokeTheirSessionWithoutTenantQueries(t *testing.T) {
	for _, role := range []string{"platform_admin", "setup_admin", "customer"} {
		t.Run(role, func(t *testing.T) {
			repo := newStubEntityRepo()
			users := &stubUserRepo{usersByID: map[string]*types.User{
				"user-1": {ID: "user-1", RoleType: role},
			}}
			refresh := newStubRefreshStore(nil)
			jwt := &logoutTokenRecorder{JWTManager: platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)}
			svc := NewServices(testDeps(repo, users, jwt), users, WithRefreshStore(refresh))
			ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "user-1", Role: role})
			if err := svc.Session.Logout(ctx, "user-1", "fam-1", ""); err != nil {
				t.Fatalf("Logout: %v", err)
			}
			if jwt.revokedSession != "fam-1" || len(refresh.revokedFamilies) != 1 || refresh.revokedFamilies[0] != "fam-1" {
				t.Fatal("both the access and refresh credentials of the session must be revoked")
			}
			if jwt.revokedUser != "" || len(refresh.revokedUsers) != 0 {
				t.Fatal("logout must not revoke the user's other sessions")
			}
			if repo.lastListEntity != "" {
				t.Fatalf("unscoped logout queried tenant entity %s", repo.lastListEntity)
			}
		})
	}
}

type unreadableRefreshStore struct{ platformauth.RefreshTokenStore }

func (unreadableRefreshStore) Get(context.Context, string) (*platformauth.RefreshTokenRecord, error) {
	return nil, errors.New("connection reset")
}

// A sign-out that cannot find its session must not answer that it signed out:
// the session would stay open.
func TestLogout_FailsWhenTheSessionCannotBeRead(t *testing.T) {
	users := &stubUserRepo{usersByID: map[string]*types.User{"user-1": {ID: "user-1"}}}
	jwt := &logoutTokenRecorder{JWTManager: platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)}
	svc := NewServices(testDeps(newStubEntityRepo(), users, jwt), users, WithRefreshStore(unreadableRefreshStore{newStubRefreshStore(nil)}))
	if err := svc.Session.Logout(context.Background(), "user-1", "", "token"); err == nil {
		t.Fatal("logout succeeded without revoking the session")
	}
}
