package authcore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisLoginLockout_LocksAfterMaxAttempts(t *testing.T) {
	srv, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	rdb := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	l := NewRedisLoginLockout(rdb, 3, time.Minute, time.Minute)
	ctx := context.Background()
	email := "user@example.com"

	for i := 0; i < 3; i++ {
		l.RecordFailure(ctx, email)
	}
	if err := l.Check(ctx, email); err == nil {
		t.Fatal("expected account locked")
	}
	l.RecordSuccess(ctx, email)
	if err := l.Check(ctx, email); err != nil {
		t.Fatal(err)
	}
}

func TestRedisLoginLockout_NilRedis_FailClosed(t *testing.T) {
	// Bug fix (bug 7): when Redis is unavailable (nil client), Check must fail
	// closed (return an error) rather than allowing login. A nil-redis no-op
	// would open an unlimited brute-force window during Redis outages.
	l := NewRedisLoginLockout(nil, 3, time.Minute, time.Minute)
	ctx := context.Background()
	l.RecordFailure(ctx, "e@test.com")
	if err := l.Check(ctx, "e@test.com"); err == nil {
		t.Fatal("expected fail-closed error when Redis is unavailable, got nil")
	}
}

// Emails are global, so the budget is one per account: no host or tenant can
// start a fresh one.
func TestRedisLoginLockout_OneBudgetPerEmail(t *testing.T) {
	srv, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	rdb := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	l := NewRedisLoginLockout(rdb, 2, time.Minute, time.Minute)
	ctx := context.Background()
	l.RecordFailure(ctx, "shared@example.com")
	l.RecordFailure(ctx, "shared@example.com")
	if err := l.Check(ctx, "shared@example.com"); err == nil {
		t.Fatal("expected the account to be locked")
	}
	if err := l.Check(ctx, "other@example.com"); err != nil {
		t.Fatalf("another account must not be locked: %v", err)
	}
}

// Redis answers a negative TTL for a lock that expired (or lost its expiry)
// between the two commands of Check; the 429 then carried "Retry-After: -0".
func TestRedisLoginLockout_RetryAfterIsNeverNegative(t *testing.T) {
	srv := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	l := NewRedisLoginLockout(rdb, 3, time.Minute, time.Minute)
	email := "user@example.com"
	if err := srv.Set(lockoutLockedPrefix+email, "1"); err != nil {
		t.Fatal(err)
	}

	var locked *AccountLockedError
	if err := l.Check(context.Background(), email); !errors.As(err, &locked) || locked.RetryAfter < 0 {
		t.Fatalf("Check = %v, want a lock with a retry time of zero or more", err)
	}
}

// The failure counter always carries the failure window: one that lost its
// expiry (a failed EXPIRE after INCR) would never reset.
func TestRedisLoginLockout_FailureCounterAlwaysExpires(t *testing.T) {
	srv, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	rdb := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	l := NewRedisLoginLockout(rdb, 5, 15*time.Minute, time.Minute)
	ctx := context.Background()
	key := l.lockoutKey(lockoutFailPrefix, "user@example.com")
	// A counter left without a TTL by an earlier crash gets one back.
	if err := rdb.Set(ctx, key, "1", 0).Err(); err != nil {
		t.Fatal(err)
	}
	l.RecordFailure(ctx, "user@example.com")
	if ttl := srv.TTL(key); ttl <= 0 || ttl > 15*time.Minute {
		t.Fatalf("failure counter TTL = %v, want the 15m window", ttl)
	}
}
