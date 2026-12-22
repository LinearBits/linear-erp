package repository

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

func newAttemptStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	return NewStore(redis.NewClient(&redis.Options{Addr: mr.Addr()}), nil, 30*24*time.Hour), mr
}

func TestBeginPINAttempt(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		prior    int
		clear    bool
		wantLock bool
	}{
		{name: "first attempt", prior: 0},
		{name: "last allowed attempt", prior: MaxAttemptsBeforeLk - 1},
		{name: "attempt past the limit locks out", prior: MaxAttemptsBeforeLk, wantLock: true},
		{name: "success clears the count", prior: MaxAttemptsBeforeLk - 1, clear: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := newAttemptStore(t)
			for i := 0; i < tc.prior; i++ {
				if err := s.BeginPINAttempt(ctx, "t", "u"); err != nil {
					t.Fatalf("prior attempt %d: %v", i, err)
				}
			}
			if tc.clear {
				s.ClearAttempts(ctx, "t", "u")
			}
			err := s.BeginPINAttempt(ctx, "t", "u")
			if got := errors.Is(err, types.ErrLockedOut); got != tc.wantLock {
				t.Fatalf("locked = %v (err %v), want %v", got, err, tc.wantLock)
			}
			if !tc.wantLock && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestBeginPINAttempt_ConcurrentGuessesCannotOverrunLimit(t *testing.T) {
	s, _ := newAttemptStore(t)
	ctx := context.Background()
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		allowed int
	)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.BeginPINAttempt(ctx, "t", "u") == nil {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != MaxAttemptsBeforeLk {
		t.Fatalf("allowed %d PIN checks, want %d", allowed, MaxAttemptsBeforeLk)
	}
}

func TestBeginPINAttempt_FailsClosed(t *testing.T) {
	s, mr := newAttemptStore(t)
	mr.Close()
	err := s.BeginPINAttempt(context.Background(), "t", "u")
	if err == nil || errors.Is(err, types.ErrLockedOut) {
		t.Fatalf("store outage must reject the attempt with an error, got %v", err)
	}
	if err := NewStore(nil, nil, 30*24*time.Hour).BeginPINAttempt(context.Background(), "t", "u"); err == nil {
		t.Fatal("missing attempt store must reject the attempt")
	}
}

// A counter left without an expiry (the request was cancelled between the old
// INCR and EXPIRE) never ran out, so its limiter stayed tripped for good. Every
// count now carries the window's expiry.
func TestRateLimitCounters_AlwaysExpire(t *testing.T) {
	ctx := context.Background()
	s, mr := newAttemptStore(t)
	links := NewRedisLinkStore(s.Rdb)
	for name, tc := range map[string]struct {
		key   string
		count func() error
	}{
		"pin attempts":    {s.AttemptsKey("t", "u"), func() error { return s.BeginPINAttempt(ctx, "t", "u") }},
		"link generate":   {linkRateGenKey("t"), func() error { return links.CheckGenerateRateLimit(ctx, "t", 10) }},
		"link claim":      {linkRateClaimKey("10.0.0.1"), func() error { return links.CheckClaimRateLimit(ctx, " 10.0.0.1 ", 20) }},
		"link claim, all": {linkRateGlobalClaimKey, func() error { return links.CheckGlobalClaimRateLimit(ctx, 120) }},
	} {
		t.Run(name, func(t *testing.T) {
			if err := mr.Set(tc.key, "2"); err != nil {
				t.Fatal(err)
			}
			if err := tc.count(); err != nil {
				t.Fatalf("count: %v", err)
			}
			if got, _ := mr.Get(tc.key); got != "3" {
				t.Fatalf("counter = %q, want 3", got)
			}
			if mr.TTL(tc.key) <= 0 {
				t.Fatal("counter has no expiry")
			}
		})
	}
}

// The attempt count alone reset hourly, so a guesser kept five PIN checks
// per user every hour, all day. Repeated lockouts now lock for longer.
func TestBeginPINAttempt_RepeatedLockoutsEscalate(t *testing.T) {
	s, mr := newAttemptStore(t)
	ctx := context.Background()
	exhaust := func(round string) {
		t.Helper()
		for i := 0; i < MaxAttemptsBeforeLk; i++ {
			if err := s.BeginPINAttempt(ctx, "t", "u"); err != nil {
				t.Fatalf("%s: attempt %d refused: %v", round, i+1, err)
			}
		}
		if err := s.BeginPINAttempt(ctx, "t", "u"); !errors.Is(err, types.ErrLockedOut) {
			t.Fatalf("%s: attempt past the limit: %v, want lockout", round, err)
		}
	}
	lockFor := func(round string, want time.Duration) {
		t.Helper()
		if got := mr.TTL(s.LockoutKey("t", "u")); got != want {
			t.Fatalf("%s: locked for %v, want %v", round, got, want)
		}
		if err := s.BeginPINAttempt(ctx, "t", "u"); !errors.Is(err, types.ErrLockedOut) {
			t.Fatalf("%s: attempt during the lock: %v", round, err)
		}
		mr.FastForward(want - time.Second)
		if err := s.BeginPINAttempt(ctx, "t", "u"); !errors.Is(err, types.ErrLockedOut) {
			t.Fatalf("%s: lock ended early: %v", round, err)
		}
		mr.FastForward(time.Second)
	}

	exhaust("first lockout")
	lockFor("first lockout", FirstPINLockout)
	if err := s.BeginPINAttempt(ctx, "t", "u"); err != nil {
		t.Fatalf("no fresh attempts after the first lock: %v", err)
	}
	s.ClearAttempts(ctx, "t", "u")
	exhaust("second lockout")
	lockFor("second lockout", SecondPINLockout)
	exhaust("third lockout")
	lockFor("third lockout", PINLockoutWindow)
	exhaust("lockout the day after a day's lock")
	lockFor("lockout the day after a day's lock", PINLockoutWindow)

	mr.FastForward(PINLockoutWindow)
	exhaust("a day without a lockout")
	lockFor("a day without a lockout", FirstPINLockout)
}

// UncountPINAttempt takes back a right PIN's own attempt and nothing else.
func TestUncountPINAttempt(t *testing.T) {
	ctx := context.Background()
	begin := func(t *testing.T, s *Store, wantLock bool) {
		t.Helper()
		err := s.BeginPINAttempt(ctx, "t", "till")
		if wantLock != errors.Is(err, types.ErrLockedOut) || (!wantLock && err != nil) {
			t.Fatalf("attempt: got %v, want locked = %v", err, wantLock)
		}
	}

	t.Run("wrong PINs stay counted", func(t *testing.T) {
		s, _ := newAttemptStore(t)
		for i := 1; i < MaxAttemptsBeforeLk; i++ {
			begin(t, s, false)
		}
		for i := 0; i < 3; i++ {
			begin(t, s, false)
			s.UncountPINAttempt(ctx, "t", "till")
		}
		begin(t, s, false)
		begin(t, s, true)
	})

	t.Run("right PINs never add up", func(t *testing.T) {
		s, _ := newAttemptStore(t)
		for i := 0; i < 3*MaxAttemptsBeforeLk; i++ {
			begin(t, s, false)
			s.UncountPINAttempt(ctx, "t", "till")
		}
	})

	t.Run("the window does not move", func(t *testing.T) {
		s, mr := newAttemptStore(t)
		begin(t, s, false)
		mr.FastForward(PINAttemptWindow / 2)
		begin(t, s, false)
		s.UncountPINAttempt(ctx, "t", "till")
		if got := mr.TTL(s.AttemptsKey("t", "till")); got != PINAttemptWindow/2 {
			t.Fatalf("window left = %v, want %v", got, PINAttemptWindow/2)
		}
	})

	t.Run("a lockout stays", func(t *testing.T) {
		s, mr := newAttemptStore(t)
		for i := 0; i < MaxAttemptsBeforeLk; i++ {
			begin(t, s, false)
		}
		begin(t, s, true)
		s.UncountPINAttempt(ctx, "t", "till")
		if mr.Exists(s.AttemptsKey("t", "till")) {
			t.Fatal("taking back an attempt that was already reset left a count behind")
		}
		begin(t, s, true)
	})
}
