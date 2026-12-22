//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Without Redis the counts live in Postgres and must follow the same rules.
func TestUncountPINAttempt_PostgresFallback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	s := NewStore(nil, pool, 30*24*time.Hour)

	const tenant = "uncount-pin-attempt-test"
	clean := func() {
		for _, till := range []string{"guessed", "shared"} {
			_, _ = pgKVDelete(context.Background(), pool, s.AttemptsKey(tenant, till), s.LockoutKey(tenant, till), s.LockoutsKey(tenant, till))
		}
	}
	clean()
	t.Cleanup(clean)

	begin := func(till string, wantLock bool) {
		t.Helper()
		err := s.BeginPINAttempt(ctx, tenant, till)
		if wantLock != errors.Is(err, types.ErrLockedOut) || (!wantLock && err != nil) {
			t.Fatalf("attempt at %s: got %v, want locked = %v", till, err, wantLock)
		}
	}

	for i := 1; i < MaxAttemptsBeforeLk; i++ {
		begin("guessed", false)
	}
	for i := 0; i < 3; i++ {
		begin("guessed", false)
		s.UncountPINAttempt(ctx, tenant, "guessed")
	}
	begin("guessed", false)
	begin("guessed", true)
	s.UncountPINAttempt(ctx, tenant, "guessed")
	begin("guessed", true)

	for i := 0; i < 3*MaxAttemptsBeforeLk; i++ {
		begin("shared", false)
		s.UncountPINAttempt(ctx, tenant, "shared")
	}
}
