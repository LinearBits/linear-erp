package authcore

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisRevocationStore_LookupRevocationState_MissingUserEpoch(t *testing.T) {
	t.Parallel()

	srv, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(srv.Close)

	store := NewRedisRevocationStore(redis.NewClient(&redis.Options{Addr: srv.Addr()}))
	revoked, revokeBefore, err := store.LookupRevocationState(
		context.Background(),
		"token-id-missing-epoch",
		"user-without-epoch",
	)
	if err != nil {
		t.Fatalf("LookupRevocationState: %v", err)
	}
	if revoked {
		t.Fatal("expected token not revoked")
	}
	if !revokeBefore.IsZero() {
		t.Fatalf("expected zero revokeBefore, got %v", revokeBefore)
	}
}

func TestRedisRevocationStore_LookupRevocationState_WithUserEpoch(t *testing.T) {
	t.Parallel()

	srv, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(srv.Close)

	userID := "user-with-epoch"
	at := time.Date(2026, 6, 24, 12, 0, 0, 0, time.UTC)
	if err := srv.Set(redisUserEpochKeyPrefix+userID, at.Format(time.RFC3339Nano)); err != nil {
		t.Fatalf("miniredis.Set: %v", err)
	}

	store := NewRedisRevocationStore(redis.NewClient(&redis.Options{Addr: srv.Addr()}))
	revoked, revokeBefore, err := store.LookupRevocationState(context.Background(), "token-id", userID)
	if err != nil {
		t.Fatalf("LookupRevocationState: %v", err)
	}
	if revoked {
		t.Fatal("expected token not revoked")
	}
	if !revokeBefore.Equal(at) {
		t.Fatalf("revokeBefore=%v want %v", revokeBefore, at)
	}
}

// Ending one session rejects the access tokens of that sign-in only.
func TestJWTManager_RevokeSessionEndsOnlyThatSignIn(t *testing.T) {
	t.Parallel()

	srv, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(srv.Close)
	store := NewCachedRevocationStore(NewRedisRevocationStore(redis.NewClient(&redis.Options{Addr: srv.Addr()})))
	m := NewJWTManagerWithRevocation("test-secret-at-least-32-bytes-long!!", time.Hour, store)
	ctx := context.Background()

	here, err := m.GenerateTokenFromClaims(&Claims{UserID: "u1", TenantID: "t1", SessionID: "fam-here"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := m.GenerateTokenFromClaims(&Claims{UserID: "u1", TenantID: "t1", SessionID: "fam-other"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.ValidateToken(ctx, here); err != nil {
		t.Fatalf("token before revoke: %v", err)
	}
	if err := m.RevokeSession(ctx, "fam-here"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ValidateToken(ctx, here); err == nil {
		t.Fatal("a token of the ended session is still accepted")
	}
	if _, err := m.ValidateToken(ctx, other); err != nil {
		t.Fatalf("the user's other session was ended: %v", err)
	}
}
