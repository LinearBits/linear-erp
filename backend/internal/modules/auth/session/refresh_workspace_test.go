package session

import (
	"context"
	"errors"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

// A refresh made on another workspace's address is refused before the token
// is claimed: the same session still refreshes on its own address.
func TestRefreshWithToken_OtherWorkspaceRefusedWithoutClaim(t *testing.T) {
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
		Users:        &flakyRoleRepo{},
		RefreshStore: store,
		JWT:          platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour),
	})

	if _, err := svc.refreshWithToken(ctx, "parent", "tenant-2"); !errors.Is(err, authtypes.ErrWrongWorkspace) {
		t.Fatalf("refresh on another workspace: err = %v, want ErrWrongWorkspace", err)
	}
	result, err := svc.refreshWithToken(ctx, "parent", "tenant-1")
	if err != nil {
		t.Fatalf("refresh on its own workspace after a refusal: %v", err)
	}
	if result.RefreshToken == "" || result.RefreshToken == "parent" {
		t.Fatalf("refresh token = %q, want a rotated one", result.RefreshToken)
	}
}
