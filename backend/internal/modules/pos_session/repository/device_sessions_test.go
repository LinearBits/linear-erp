package repository

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func newDeviceSessionStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewStore(rdb, nil, time.Hour), mr
}

func TestRevokeDeviceSessions_RevokesEachLiveTokenUntilItsExpiry(t *testing.T) {
	store, mr := newDeviceSessionStore(t)
	ctx := context.Background()
	now := time.Now()
	if err := store.TrackDeviceSession(ctx, "device-1", "jti-short", now.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.TrackDeviceSession(ctx, "device-1", "jti-long", now.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.TrackDeviceSession(ctx, "device-2", "jti-other-till", now.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if ttl := mr.TTL(deviceSessionsKey("device-1")); ttl < 29*time.Minute || ttl > 31*time.Minute {
		t.Fatalf("session index outlives or undercuts its longest token: %v", ttl)
	}

	if err := store.RevokeDeviceSessions(ctx, "device-1"); err != nil {
		t.Fatal(err)
	}
	for jti, want := range map[string]time.Duration{"jti-short": 10 * time.Minute, "jti-long": 30 * time.Minute} {
		key := jwtRevokedKeyPrefix + jti
		if !mr.Exists(key) {
			t.Fatalf("token %s issued at the unbound till was not revoked", jti)
		}
		if ttl := mr.TTL(key); ttl < want-time.Minute || ttl > want+time.Minute {
			t.Fatalf("revocation of %s lasts %v, want about %v", jti, ttl, want)
		}
	}
	if mr.Exists(jwtRevokedKeyPrefix + "jti-other-till") {
		t.Fatal("unbinding one till revoked another till's cashier session")
	}
	if mr.Exists(deviceSessionsKey("device-1")) {
		t.Fatal("revoked sessions stayed indexed under the till")
	}
	if err := store.RevokeDeviceSessions(ctx, "device-1"); err != nil {
		t.Fatalf("a repeated unbind must succeed: %v", err)
	}
}

func TestTrackDeviceSession_PrunesExpiredTokens(t *testing.T) {
	store, mr := newDeviceSessionStore(t)
	ctx := context.Background()
	if err := store.TrackDeviceSession(ctx, "device-1", "jti-old", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.TrackDeviceSession(ctx, "device-1", "jti-new", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	members, err := mr.ZMembers(deviceSessionsKey("device-1"))
	if err != nil || len(members) != 1 || members[0] != "jti-new" {
		t.Fatalf("expired session kept in the till's index: %v, %v", members, err)
	}
	if err := store.TrackDeviceSession(ctx, "", "jti", time.Now()); err == nil {
		t.Fatal("tracked a session without a device")
	}
}

// A Redis failure while looking a pairing code up is an outage, not an
// invalid code: it was reported as 401 "invalid or expired pairing token".
func TestAtomicClaim_StoreFailureIsNotAnInvalidCode(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	mr.Close()
	_, err = NewRedisLinkStore(rdb).AtomicClaim(context.Background(), "12345678", 8)
	if err == nil || apperr.HTTPStatus(err) == http.StatusUnauthorized {
		t.Fatalf("store failure reported as an invalid pairing code: %v", err)
	}
}
