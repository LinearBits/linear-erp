package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRemoveSecurityListItemPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dsn := testutil.RequireIntegrationDB(t)
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	// The app pool's isolation, under which racing updates fail serialization.
	db.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repo := NewUserRepository(pool).(SecurityListStore)
	writer := NewUserRepository(pool)

	const codes = 10
	seed := func(t *testing.T) (string, string) {
		t.Helper()
		tenantID, userID := uuid.NewString(), uuid.NewString()
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM user_preferences WHERE tenant_id = $1`, tenantID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM workspace_members WHERE id = $1`, userID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
		})
		if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'security list test')`, tenantID); err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, 'x', 'active')`,
			userID, tenantID, userID+"@example.com"); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		list := make([]string, codes)
		for i := range list {
			list[i] = fmt.Sprintf("h%d", i)
		}
		raw, _ := json.Marshal(map[string]any{"two_factor_enabled": true, "totp_secret": "sealed", "mfa_recovery_codes": list})
		msg := json.RawMessage(raw)
		if _, err := writer.MergeUserPreferences(ctx, tenantID, userID, types.UserPreferencesPatch{SecuritySettings: &msg}); err != nil {
			t.Fatalf("seed settings: %v", err)
		}
		return tenantID, userID
	}
	stored := func(t *testing.T, tenantID, userID string) map[string]any {
		t.Helper()
		prefs, err := writer.GetUserPreferences(ctx, tenantID, userID)
		if err != nil || prefs == nil {
			t.Fatalf("get: %v %v", prefs, err)
		}
		return decodePrefColumn(t, prefs.SecuritySettings)
	}

	t.Run("an item is removed once and other keys are kept", func(t *testing.T) {
		tenantID, userID := seed(t)
		remaining, removed, err := repo.RemoveSecurityListItem(ctx, tenantID, userID, "mfa_recovery_codes", "h3")
		if err != nil || !removed || remaining != codes-1 {
			t.Fatalf("first removal = %d %v %v", remaining, removed, err)
		}
		if _, removed, err := repo.RemoveSecurityListItem(ctx, tenantID, userID, "mfa_recovery_codes", "h3"); err != nil || removed {
			t.Fatalf("second removal of the same item = %v %v, want refused", removed, err)
		}
		got := stored(t, tenantID, userID)
		if got["two_factor_enabled"] != true || got["totp_secret"] != "sealed" {
			t.Fatalf("other keys changed: %v", got)
		}
	})

	t.Run("racing removals of different items each remove exactly theirs", func(t *testing.T) {
		tenantID, userID := seed(t)
		var wg sync.WaitGroup
		results := make([]bool, codes)
		errs := make([]error, codes)
		for i := range codes {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_, results[i], errs[i] = repo.RemoveSecurityListItem(ctx, tenantID, userID, "mfa_recovery_codes", fmt.Sprintf("h%d", i))
			}(i)
		}
		wg.Wait()
		for i := range codes {
			if errs[i] != nil || !results[i] {
				t.Fatalf("removal %d = %v %v", i, results[i], errs[i])
			}
		}
		if left, _ := stored(t, tenantID, userID)["mfa_recovery_codes"].([]any); len(left) != 0 {
			t.Fatalf("spent items are back: %v", left)
		}
	})

	t.Run("racing removals of one item succeed once", func(t *testing.T) {
		tenantID, userID := seed(t)
		var wg sync.WaitGroup
		var mu sync.Mutex
		wins := 0
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, removed, err := repo.RemoveSecurityListItem(ctx, tenantID, userID, "mfa_recovery_codes", "h0")
				if err != nil {
					t.Errorf("remove: %v", err)
				}
				if removed {
					mu.Lock()
					wins++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if wins != 1 {
			t.Fatalf("one item was spent %d times", wins)
		}
	})
}
