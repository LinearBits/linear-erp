package session

import (
	"context"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

type rotateUserRepo struct {
	fakeUserRepo
	users []authtypes.User
}

func (r *rotateUserRepo) ListByTenant(_ context.Context, _ string, limit, offset int) ([]authtypes.User, int64, error) {
	if offset >= len(r.users) {
		return nil, int64(len(r.users)), nil
	}
	end := min(offset+limit, len(r.users))
	return r.users[offset:end], int64(len(r.users)), nil
}

// Rotating a tenant's tokens must end its refresh sessions too: with only the
// access-token epoch moved, the next refresh would mint a working token again.
func TestRevokeAllTenantTokens_RevokesRefreshSessions(t *testing.T) {
	store := platformauth.NewMemoryRefreshTokenStore()
	now := time.Now()
	ctx := context.Background()
	for _, tok := range []struct{ token, user string }{{"rt-a", "u-a"}, {"rt-b", "u-b"}} {
		if err := store.Store(ctx, tok.token, platformauth.RefreshTokenRecord{
			FamilyID: "fam-" + tok.user, UserID: tok.user, TenantID: "t1",
			FamilyStartedAt: now, ExpiresAt: now.Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	repo := &rotateUserRepo{users: []authtypes.User{{ID: "u-a"}, {ID: "u-b"}}}
	svc := newTestService(Deps{
		JWT:          platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour),
		RefreshStore: store,
		Users:        repo,
		Audit:        audit.NullWriter{},
	})
	n, err := svc.RevokeAllTenantTokens(ctx, "t1")
	if err != nil {
		t.Fatalf("RevokeAllTenantTokens: %v", err)
	}
	if n != 2 {
		t.Fatalf("revoked=%d, want 2", n)
	}
	for _, token := range []string{"rt-a", "rt-b"} {
		rec, err := store.Get(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		if rec != nil {
			t.Fatalf("refresh token %s still valid after tenant rotation", token)
		}
	}
}
