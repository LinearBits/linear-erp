package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

// Whoever runs the tills sees who is locked out, and letting one person back in
// touches nobody else and starts them from the shortest lockout again.
func TestPINLocks(t *testing.T) {
	ctx := context.Background()
	s, _ := newAttemptStore(t)
	lock := func(user string) {
		t.Helper()
		for i := 0; i <= MaxAttemptsBeforeLk; i++ {
			_ = s.BeginPINAttempt(ctx, "t", user)
		}
		if err := s.BeginPINAttempt(ctx, "t", user); !errors.Is(err, types.ErrLockedOut) {
			t.Fatalf("%s: err = %v, want locked out", user, err)
		}
	}
	lock("karim")
	lock("sara")
	_ = s.BeginPINAttempt(ctx, "t", "mona")

	locks, err := s.PINLocks(ctx, "t", []string{"karim", "sara", "mona"})
	if err != nil {
		t.Fatal(err)
	}
	if len(locks) != 2 || locks["karim"].IsZero() || locks["sara"].IsZero() {
		t.Fatalf("locks = %v, want Karim and Sara", locks)
	}
	if other, err := s.PINLocks(ctx, "other", []string{"karim"}); err != nil || len(other) != 0 {
		t.Fatalf("another workspace sees locks %v, %v", other, err)
	}

	if err := s.ClearPINLock(ctx, "t", "karim"); err != nil {
		t.Fatal(err)
	}
	if err := s.BeginPINAttempt(ctx, "t", "karim"); err != nil {
		t.Fatalf("after the lock was cleared: %v", err)
	}
	if n, _ := s.Rdb.Exists(ctx, s.LockoutsKey("t", "karim")).Result(); n != 0 {
		t.Fatal("the count of earlier lockouts was kept")
	}
	if err := s.BeginPINAttempt(ctx, "t", "sara"); !errors.Is(err, types.ErrLockedOut) {
		t.Fatalf("Sara: err = %v, want still locked out", err)
	}
	if locks, err := s.PINLocks(ctx, "t", nil); err != nil || len(locks) != 0 {
		t.Fatalf("nobody asked about: %v, %v", locks, err)
	}
}
