package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func rawPref(s string) *json.RawMessage {
	raw := json.RawMessage(s)
	return &raw
}

func decodePrefColumn(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return m
}

func TestMergeUserPreferencesPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres merge test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	repo := NewUserRepository(pool)

	// Preferences are stored under the account's own tenant.
	newUser := func(t *testing.T) (string, string) {
		t.Helper()
		tenantID, userID := uuid.NewString(), uuid.NewString()
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM user_preferences WHERE tenant_id = $1`, tenantID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM workspace_members WHERE id = $1`, userID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
		})
		if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'pref test tenant')`, tenantID); err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, 'x', 'active')`,
			userID, tenantID, userID+"@example.com"); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		return tenantID, userID
	}

	cases := []struct {
		name    string
		patches []types.UserPreferencesPatch
		check   func(t *testing.T, p *types.UserPreferences)
	}{
		{
			name: "patch keys merge into existing keys of the same column",
			patches: []types.UserPreferencesPatch{
				{LayoutSettings: rawPref(`{"sidebar_collapsed":true,"density":"compact"}`), ThemePreferences: rawPref(`{"theme":"dark"}`)},
				{LayoutSettings: rawPref(`{"density":"comfortable","pinned":["a"]}`)},
			},
			check: func(t *testing.T, p *types.UserPreferences) {
				want := map[string]any{"sidebar_collapsed": true, "density": "comfortable", "pinned": []any{"a"}}
				if got := decodePrefColumn(t, p.LayoutSettings); !reflect.DeepEqual(got, want) {
					t.Fatalf("layout_settings = %v, want %v", got, want)
				}
				if got := decodePrefColumn(t, p.ThemePreferences); got["theme"] != "dark" {
					t.Fatalf("untouched column changed: %v", got)
				}
			},
		},
		{
			name: "a key set to null is deleted",
			patches: []types.UserPreferencesPatch{
				{TableColumns: rawPref(`{"products":["name"],"orders":["id"]}`)},
				{TableColumns: rawPref(`{"products":null}`)},
			},
			check: func(t *testing.T, p *types.UserPreferences) {
				want := map[string]any{"orders": []any{"id"}}
				if got := decodePrefColumn(t, p.TableColumns); !reflect.DeepEqual(got, want) {
					t.Fatalf("table_columns = %v, want %v", got, want)
				}
			},
		},
		{
			name: "null keys on first insert are dropped",
			patches: []types.UserPreferencesPatch{
				{PageVisits: rawPref(`{"/a":3,"/b":null}`)},
			},
			check: func(t *testing.T, p *types.UserPreferences) {
				want := map[string]any{"/a": float64(3)}
				if got := decodePrefColumn(t, p.PageVisits); !reflect.DeepEqual(got, want) {
					t.Fatalf("page_visits = %v, want %v", got, want)
				}
			},
		},
		{
			name: "column sent as null resets it",
			patches: []types.UserPreferencesPatch{
				{AppSettings: rawPref(`{"a":1}`)},
				{AppSettings: rawPref(`null`)},
			},
			check: func(t *testing.T, p *types.UserPreferences) {
				if got := decodePrefColumn(t, p.AppSettings); len(got) != 0 {
					t.Fatalf("app_settings = %v, want {}", got)
				}
			},
		},
		{
			name: "whole-object columns are replaced",
			patches: []types.UserPreferencesPatch{
				{SecuritySettings: rawPref(`{"totp_enabled":true,"totp_pending":"s"}`), CurrentSession: rawPref(`{"tenant_id":"t","company_id":"c"}`)},
				{SecuritySettings: rawPref(`{"totp_enabled":true}`), CurrentSession: rawPref(`{"tenant_id":"t"}`)},
			},
			check: func(t *testing.T, p *types.UserPreferences) {
				if got := decodePrefColumn(t, p.SecuritySettings); !reflect.DeepEqual(got, map[string]any{"totp_enabled": true}) {
					t.Fatalf("security_settings = %v", got)
				}
				if got := decodePrefColumn(t, p.CurrentSession); !reflect.DeepEqual(got, map[string]any{"tenant_id": "t"}) {
					t.Fatalf("current_session = %v", got)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tenantID, userID := newUser(t)
			var out *types.UserPreferences
			for i, patch := range tc.patches {
				merged, err := repo.MergeUserPreferences(ctx, tenantID, userID, patch)
				out = merged
				if err != nil {
					t.Fatalf("patch %d: %v", i, err)
				}
			}
			tc.check(t, out)
		})
	}

	t.Run("concurrent writers of different keys keep every key", func(t *testing.T) {
		tenantID, userID := newUser(t)
		const writers = 12
		var wg sync.WaitGroup
		errs := make(chan error, writers)
		for i := 0; i < writers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_, err := repo.MergeUserPreferences(ctx, tenantID, userID, types.UserPreferencesPatch{
					ViewPreferences: rawPref(fmt.Sprintf(`{"k%d":%d}`, i, i)),
				})
				errs <- err
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("concurrent merge: %v", err)
			}
		}
		prefs, err := repo.GetUserPreferences(ctx, tenantID, userID)
		if err != nil || prefs == nil {
			t.Fatalf("get: %v %v", prefs, err)
		}
		if got := decodePrefColumn(t, prefs.ViewPreferences); len(got) != writers {
			t.Fatalf("view_preferences kept %d of %d keys: %v", len(got), writers, got)
		}
	})
}
