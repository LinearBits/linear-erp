package repository

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestClaimSessionRefresh_OneClaimPerToken(t *testing.T) {
	store, mr := newDeviceSessionStore(t)
	ctx := context.Background()
	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		won int
	)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := store.ClaimSessionRefresh(ctx, "jti-1", "claim", time.Minute)
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				won++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if won != 1 {
		t.Fatalf("%d refreshes claimed one token, want 1", won)
	}
	key := jwtRevokedKeyPrefix + "jti-1"
	if !mr.Exists(key) || mr.TTL(key) <= 0 || mr.TTL(key) > time.Minute {
		t.Fatalf("claimed token is not revoked until its expiry (ttl %v)", mr.TTL(key))
	}
	if err := mr.Set(jwtRevokedKeyPrefix+"jti-out", "1"); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.ClaimSessionRefresh(ctx, "jti-out", "claim", time.Minute); ok || err != nil {
		t.Fatalf("a signed-out token was claimed for a refresh: %v, %v", ok, err)
	}
}

func TestReleaseSessionRefresh_KeepsRevocationsByOthers(t *testing.T) {
	store, mr := newDeviceSessionStore(t)
	ctx := context.Background()
	key := jwtRevokedKeyPrefix + "jti-1"
	if ok, err := store.ClaimSessionRefresh(ctx, "jti-1", "claim-a", time.Minute); !ok || err != nil {
		t.Fatalf("claim: %v, %v", ok, err)
	}
	if err := store.ReleaseSessionRefresh(ctx, "jti-1", "claim-b"); err != nil || !mr.Exists(key) {
		t.Fatalf("another refresh's release restored the token: %v", err)
	}
	if err := store.ReleaseSessionRefresh(ctx, "jti-1", "claim-a"); err != nil || mr.Exists(key) {
		t.Fatalf("failed refresh did not restore its token: %v", err)
	}

	if ok, err := store.ClaimSessionRefresh(ctx, "jti-1", "claim-c", time.Minute); !ok || err != nil {
		t.Fatalf("claim after release: %v, %v", ok, err)
	}
	if err := mr.Set(key, "1"); err != nil {
		t.Fatal(err)
	}
	if err := store.ReleaseSessionRefresh(ctx, "jti-1", "claim-c"); err != nil || !mr.Exists(key) {
		t.Fatalf("a failed refresh undid a sign-out: %v", err)
	}
}
