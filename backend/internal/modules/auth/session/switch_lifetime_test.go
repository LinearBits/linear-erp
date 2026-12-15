package session

import (
	"context"
	"net/http"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A company/role switch mints its refresh token into the running sign-in: the
// token keeps the sign-in's start, and a revoked sign-in gets a 401, not a 500.
func TestSwitchTokensKeepSignInLifetime(t *testing.T) {
	store := platformauth.NewMemoryRefreshTokenStore()
	jwtMgr := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)
	svc := newTestService(Deps{JWT: jwtMgr, RefreshStore: store})
	ctx := context.Background()
	user := &authtypes.User{ID: "user-1", Email: "u@example.com"}

	signIn := time.Now().Add(-20 * 24 * time.Hour)
	if err := store.Store(ctx, "login-token", platformauth.RefreshTokenRecord{
		FamilyID: "sess-1", UserID: user.ID, TenantID: "tenant-1",
		FamilyStartedAt: signIn, ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	identity := &Identity{TenantID: "tenant-1", CompanyID: "c2", SessionID: "sess-1", Companies: []claims.CompanyClaim{}}
	_, refresh, err := svc.generateTokens(ctx, user, identity)
	if err != nil {
		t.Fatalf("generateTokens: %v", err)
	}
	rec, err := store.Get(ctx, refresh)
	if err != nil || rec == nil {
		t.Fatalf("Get = %+v, %v", rec, err)
	}
	if !rec.FamilyStartedAt.Equal(signIn) {
		t.Fatalf("switch token family start = %v, want sign-in %v", rec.FamilyStartedAt, signIn)
	}
	if rec.ExpiresAt.After(signIn.Add(platformauth.RefreshSessionMaxLifetime)) {
		t.Fatalf("switch token expires %v, past the sign-in's lifetime", rec.ExpiresAt)
	}

	if err := store.RevokeFamily(ctx, "sess-1"); err != nil {
		t.Fatal(err)
	}
	identity = &Identity{TenantID: "tenant-1", CompanyID: "c3", SessionID: "sess-1", Companies: []claims.CompanyClaim{}}
	if _, _, err := svc.generateTokens(ctx, user, identity); apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("switch in a revoked sign-in = %v, want 401", err)
	}
}
