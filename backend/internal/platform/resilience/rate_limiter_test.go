package resilience

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestIsAuthRateLimitKey(t *testing.T) {
	// Auth-sensitive keys (matched by substring) must fail CLOSED on Redis error.
	// "auth:change_password:<user>" is the key the auth module constructs.
	authKeys := []string{
		"auth:change_password:user-123",
		"login:1.2.3.4",
		"reset:password:user-9",
		"session:token:abc",
	}
	for _, k := range authKeys {
		if !isAuthRateLimitKey(k) {
			t.Errorf("isAuthRateLimitKey(%q) = false, want true", k)
		}
	}
	nonAuthKeys := []string{"rl:ip:1.2.3.4", "rl:fn:report:tenant-1", "rl:tenant:t-9"}
	for _, k := range nonAuthKeys {
		if isAuthRateLimitKey(k) {
			t.Errorf("isAuthRateLimitKey(%q) = true, want false", k)
		}
	}
}

func TestInMemoryRateLimiter_AllowThenReject(t *testing.T) {
	l := NewInMemoryRateLimiter()
	ctx := context.Background()
	if ok, _ := l.Allow(ctx, "k", 1, time.Minute); !ok {
		t.Fatal("first request should be allowed")
	}
	if ok, _ := l.Allow(ctx, "k", 1, time.Minute); ok {
		t.Fatal("second request should be rejected (over limit)")
	}
}

func TestDistributedRateLimiter_NilRedis_UsesBackup(t *testing.T) {
	// With nil Redis, Allow must use the in-memory backup (no panic, no fail-open).
	d := NewRateLimiter(nil)
	ctx := context.Background()
	if ok, err := d.Allow(ctx, "auth:change_password:u1", 1, time.Minute); err != nil || !ok {
		t.Fatalf("first allow: ok=%v err=%v, want ok=true err=nil", ok, err)
	}
	if ok, err := d.Allow(ctx, "auth:change_password:u1", 1, time.Minute); err != nil || ok {
		t.Fatalf("second allow: ok=%v err=%v, want ok=false err=nil", ok, err)
	}
}

// Two hits stamped with the same microsecond (parallel requests, two replicas)
// used to be one sorted-set member: the second overwrote the first, so such a
// burst was never counted and never limited.
func TestSlidingWindowScript_CountsHitsInTheSameMicrosecond(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	ctx := context.Background()

	now := time.Now().UnixMicro()
	window := time.Minute.Microseconds()
	var got []int
	for range 4 {
		allowed, err := slidingWindowScript.Run(ctx, rdb, []string{"rl:same-instant"}, now, window, 2, 60).Int()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, allowed)
	}
	if want := []int{1, 1, 0, 0}; !slices.Equal(got, want) {
		t.Fatalf("four hits in one microsecond against a limit of 2 = %v, want %v", got, want)
	}
}
