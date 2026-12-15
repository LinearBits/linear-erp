package session

import (
	"context"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// captureRefreshStore records the expiresAt handed to Store so the test can
// assert it is derived from the injected clock rather than the wall clock.
type captureRefreshStore struct {
	*platformauth.MemoryRefreshTokenStore
	expiresAt time.Time
	stored    bool
}

func (c *captureRefreshStore) Store(_ context.Context, _ string, rec platformauth.RefreshTokenRecord) error {
	c.expiresAt = rec.ExpiresAt
	c.stored = true
	return nil
}

// TestGenerateTokensUsesInjectedClockForExpiry proves that refresh-token expiry
// is computed from the injected Clock, making it deterministic under test. With
// the wall-clock time.Now() this assertion could not be pinned to an exact value.
func TestGenerateTokensUsesInjectedClockForExpiry(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store := &captureRefreshStore{MemoryRefreshTokenStore: platformauth.NewMemoryRefreshTokenStore()}
	jwtMgr := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)

	svc := newTestService(Deps{JWT: jwtMgr, RefreshStore: store, Clock: pluginkit.FixedClock{Fixed: fixed}})

	user := &authtypes.User{ID: "user-1", Email: "u@example.com"}
	// Non-nil Companies skips the userRepo enrichment path so userRepo can be nil.
	identity := &Identity{TenantID: "tenant-1", Companies: []claims.CompanyClaim{}}

	_, refreshToken, err := svc.generateTokens(context.Background(), user, identity)
	if err != nil {
		t.Fatalf("generateTokens: %v", err)
	}
	if refreshToken == "" {
		t.Fatal("expected a refresh token to be issued")
	}
	if !store.stored {
		t.Fatal("expected the refresh store to receive a token")
	}

	want := fixed.Add(refreshTokenExpiry)
	if !store.expiresAt.Equal(want) {
		t.Fatalf("expiresAt = %v, want %v (must be derived from the injected clock)", store.expiresAt, want)
	}
}

// TestNowFallsBackToWallClock verifies the fail-safe: a Service with no injected
// clock still returns a sane (non-zero) time rather than erroring.
func TestNowFallsBackToWallClock(t *testing.T) {
	svc := &Service{}
	if svc.now(context.Background()).IsZero() {
		t.Fatal("now() with nil clock must fall back to the wall clock, got zero time")
	}
}

func TestIssueRefreshSession_UsesInjectedClock(t *testing.T) {
	fixed := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	store := &captureRefreshStore{MemoryRefreshTokenStore: platformauth.NewMemoryRefreshTokenStore()}
	jwtMgr := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)
	svc := newTestService(Deps{JWT: jwtMgr, RefreshStore: store, Clock: pluginkit.FixedClock{Fixed: fixed}})

	token, expiresIn, err := svc.IssueRefreshSession(context.Background(), "user-1", "tenant-1", "", "")
	if err != nil {
		t.Fatalf("IssueRefreshSession: %v", err)
	}
	if token == "" {
		t.Fatal("expected a refresh token")
	}
	if expiresIn != refreshTokenExpiry {
		t.Fatalf("expiresIn=%v want %v", expiresIn, refreshTokenExpiry)
	}
	if !store.stored {
		t.Fatal("expected refresh store to receive the token")
	}
	want := fixed.Add(refreshTokenExpiry)
	if !store.expiresAt.Equal(want) {
		t.Fatalf("expiresAt = %v, want %v", store.expiresAt, want)
	}
}
