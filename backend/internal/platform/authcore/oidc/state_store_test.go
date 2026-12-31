package oidc

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisStateStore_RoundTripSingleUseAndExpiry(t *testing.T) {
	srv := miniredis.RunT(t)
	rdbA := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	rdbB := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() {
		_ = rdbA.Close()
		_ = rdbB.Close()
	}()

	storeA := NewRedisStateStore(rdbA)
	storeB := NewRedisStateStore(rdbB)
	want := PendingState{
		RedirectURI:     "https://acme.example.com/auth/callback",
		TenantWorkspace: "acme",
		Issuer:          "https://idp.example.com",
		ClientID:        "client-acme",
		Nonce:           "nonce-1",
		ExpiresAt:       time.Now().Add(5 * time.Minute),
	}
	if err := storeA.Put(t.Context(), "state-1", want, 5*time.Minute); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, ok, err := storeB.Consume(t.Context(), "state-1")
	if err != nil || !ok {
		t.Fatalf("Consume from second instance = (%+v, %v, %v), want ok", got, ok, err)
	}
	if got.RedirectURI != want.RedirectURI || got.TenantWorkspace != want.TenantWorkspace ||
		got.Issuer != want.Issuer || got.ClientID != want.ClientID || got.Nonce != want.Nonce {
		t.Fatalf("got = %+v, want %+v", got, want)
	}

	// Single-use: a second consume must fail.
	if _, again, err := storeB.Consume(t.Context(), "state-1"); err != nil || again {
		t.Fatalf("second Consume = (%v, %v), want false/nil", again, err)
	}

	// Expired pending payload must be rejected even if still in store.
	if err := storeA.Put(t.Context(), "stale", PendingState{ExpiresAt: time.Now().Add(-time.Second)}, time.Minute); err != nil {
		t.Fatalf("Put stale: %v", err)
	}
	if _, ok, err := storeB.Consume(t.Context(), "stale"); err != nil || ok {
		t.Fatalf("expired Consume = (%v, %v), want false", ok, err)
	}
}
