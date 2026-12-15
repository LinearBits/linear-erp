package session

import (
	"context"
	"errors"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

type flakyRoleRepo struct {
	companyScopedResolverRepo
	roleErrs int
}

func (r *flakyRoleRepo) FindByID(context.Context, string) (*authtypes.User, error) {
	return &authtypes.User{ID: "user-1", TenantID: "tenant-1", Status: "active", RoleType: "cashier"}, nil
}

func (r *flakyRoleRepo) GetTenantLifecycle(context.Context, string) (string, error) {
	return "active", nil
}

func (r *flakyRoleRepo) GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error) {
	if r.roleErrs > 0 {
		r.roleErrs--
		return "", errors.New("connection reset")
	}
	return r.companyScopedResolverRepo.GetEffectiveRoleForUser(ctx, userID)
}

// A refresh that fails after claiming its token for a reason that is not the
// caller's must give the claim back: the client's retry rotates the token
// instead of being refused as a duplicate or, later, as reuse.
func TestRefreshWithToken_ReleasesClaimAfterTransientFailure(t *testing.T) {
	ctx := context.Background()
	store := platformauth.NewMemoryRefreshTokenStore()
	now := time.Now()
	if err := store.Store(ctx, "parent", platformauth.RefreshTokenRecord{
		FamilyID: "family-1", UserID: "user-1", TenantID: "tenant-1",
		FamilyStartedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	svc := newTestService(Deps{
		Users:        &flakyRoleRepo{roleErrs: 1},
		RefreshStore: store,
		JWT:          platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour),
	})

	if _, err := svc.refreshWithToken(ctx, "parent", "tenant-1"); err == nil {
		t.Fatal("first refresh: want the role lookup error")
	}
	result, err := svc.refreshWithToken(ctx, "parent", "tenant-1")
	if err != nil {
		t.Fatalf("retry after a transient failure: %v", err)
	}
	if result.RefreshToken == "" || result.RefreshToken == "parent" {
		t.Fatalf("retry refresh token = %q, want a rotated one", result.RefreshToken)
	}
}
