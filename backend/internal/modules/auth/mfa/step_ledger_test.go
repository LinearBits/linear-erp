package mfa

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

var errStoreDown = errors.New("store down")

// fakeStrictLimiter is a Redis-backed limiter stand-in: a set of claimed keys,
// or an outage when down is set.
type fakeStrictLimiter struct {
	down    bool
	claimed map[string]bool
}

func (f *fakeStrictLimiter) TryAllow(_ context.Context, key string, _ int, _ time.Duration) (bool, error) {
	if f.down {
		return false, errStoreDown
	}
	if f.claimed[key] {
		return false, nil
	}
	f.claimed[key] = true
	return true, nil
}

// Allow mirrors the production limiter: an auth key fails closed on an outage.
func (f *fakeStrictLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	ok, err := f.TryAllow(ctx, key, limit, window)
	if err != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return false, nil
	}
	return ok, nil
}

func TestClaimTOTPStep(t *testing.T) {
	ctx := context.Background()
	newStores := func(redisDown, ledgerDown bool) (*fakeStrictLimiter, *fakeTOTPLedger) {
		return &fakeStrictLimiter{down: redisDown, claimed: map[string]bool{}},
			&fakeTOTPLedger{down: ledgerDown, used: map[string]bool{}}
	}

	t.Run("both stores up: first claim wins, replay refused", func(t *testing.T) {
		rl, led := newStores(false, false)
		s := newTestServiceWith(newTestRepo(nil), rl, led)
		if !s.claimStep(ctx, "u1", "t1", 100) {
			t.Fatal("first claim refused")
		}
		if s.claimStep(ctx, "u1", "t1", 100) {
			t.Fatal("replayed step accepted")
		}
		if !s.claimStep(ctx, "u1", "t1", 101) {
			t.Fatal("next step refused")
		}
	})

	t.Run("redis down: ledger keeps logins working and blocks replay", func(t *testing.T) {
		rl, led := newStores(true, false)
		s := newTestServiceWith(newTestRepo(nil), rl, led)
		if !s.claimStep(ctx, "u1", "t1", 200) {
			t.Fatal("login refused during a Redis outage")
		}
		if s.claimStep(ctx, "u1", "t1", 200) {
			t.Fatal("replay accepted during a Redis outage")
		}
	})

	t.Run("step claimed during an outage stays used after redis recovers", func(t *testing.T) {
		rl, led := newStores(true, false)
		s := newTestServiceWith(newTestRepo(nil), rl, led)
		if !s.claimStep(ctx, "u1", "t1", 300) {
			t.Fatal("claim during outage refused")
		}
		rl.down = false
		if s.claimStep(ctx, "u1", "t1", 300) {
			t.Fatal("step consumed during the outage was accepted again")
		}
	})

	t.Run("ledger down: redis alone decides", func(t *testing.T) {
		rl, led := newStores(false, true)
		s := newTestServiceWith(newTestRepo(nil), rl, led)
		if !s.claimStep(ctx, "u1", "t1", 400) {
			t.Fatal("claim refused with Redis up")
		}
		if s.claimStep(ctx, "u1", "t1", 400) {
			t.Fatal("replay accepted with Redis up")
		}
	})

	t.Run("both stores down: fail closed", func(t *testing.T) {
		rl, led := newStores(true, true)
		s := newTestServiceWith(newTestRepo(nil), rl, led)
		if s.claimStep(ctx, "u1", "t1", 500) {
			t.Fatal("claim accepted with no store answering")
		}
	})
}

func TestVerifyUserMFAToken_RedisOutageUsesLedger(t *testing.T) {
	ctx := context.Background()
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "LinearBits", AccountName: "mfa@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Login reads the settings on the user row, not the preferences the
	// totp_last_step write goes to, so only the step claim stops a replay.
	user := &types.User{
		ID: "u-mfa",
		SecuritySettings: mustJSON(map[string]any{
			"two_factor_enabled": true,
			"totp_secret":        sealTestSecret("u-mfa", key.Secret()),
		}),
	}
	svc := newTestServiceWith(newTestRepo(nil), &fakeStrictLimiter{down: true, claimed: map[string]bool{}}, &fakeTOTPLedger{used: map[string]bool{}})
	if !svc.VerifyToken(ctx, user, "t1", code) {
		t.Fatal("valid code refused during a Redis outage")
	}
	if svc.VerifyToken(ctx, user, "t1", code) {
		t.Fatal("code replayed during a Redis outage")
	}
}

// TestPostgresTOTPStepLedger runs the ledger SQL against the migrated
// integration database. It needs INTEGRATION_DATABASE_URL.
func TestPostgresTOTPStepLedger(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)

	// Users are unique per run so the shared database's rows never collide.
	// A step belongs to an account and carries that account's own tenant:
	// u1 and u4 are tenant accounts, u2 and u3 tenant-less ones.
	u1, u2, u3, u4 := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	userIDs := []string{u1, u2, u3, u4}
	tenantID := uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM auth_totp_used_steps WHERE user_id = ANY($1::uuid[])`, userIDs)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspace_members WHERE id = ANY($1::uuid[])`, userIDs)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'totp ledger tenant')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	for userID, userTenant := range map[string]*string{u1: &tenantID, u2: nil, u3: nil, u4: &tenantID} {
		if _, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, 'x', 'active')`,
			userID, userTenant, userID+"@example.com"); err != nil {
			t.Fatalf("insert user %s: %v", userID, err)
		}
	}

	ledger := NewPostgresStepLedger(pool)
	if ok, err := ledger.Claim(ctx, u1, tenantID, 42); err != nil || !ok {
		t.Fatalf("first claim = %v, %v", ok, err)
	}
	if ok, err := ledger.Claim(ctx, u1, tenantID, 42); err != nil || ok {
		t.Fatalf("replayed claim = %v, %v", ok, err)
	}
	if ok, err := ledger.Claim(ctx, u2, "", 42); err != nil || !ok {
		t.Fatalf("other user, no tenant = %v, %v", ok, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE auth_totp_used_steps SET used_at = now() - interval '2 hours' WHERE user_id = $1`, u1); err != nil {
		t.Fatal(err)
	}
	if ok, err := ledger.Claim(ctx, u1, tenantID, 43); err != nil || !ok {
		t.Fatalf("claim after expiry = %v, %v", ok, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM auth_totp_used_steps WHERE user_id = $1`, u1).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("stale rows for u1 were not pruned: %d rows", n)
	}

	// Another user's stale rows go too, so users who never sign in again do
	// not leave rows behind forever.
	if _, err := pool.Exec(ctx, `UPDATE auth_totp_used_steps SET used_at = now() - interval '2 hours' WHERE user_id = $1`, u2); err != nil {
		t.Fatal(err)
	}
	if ok, err := ledger.Claim(ctx, u3, "", 44); err != nil || !ok {
		t.Fatalf("u3 claim = %v, %v", ok, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM auth_totp_used_steps WHERE user_id = $1`, u2).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("another user's stale rows were not pruned: %d rows", n)
	}

	// The same code submitted concurrently is accepted exactly once.
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, err := ledger.Claim(ctx, u4, tenantID, 77); err == nil && ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("concurrent claims of one step: %d accepted, want 1", wins.Load())
	}
}
