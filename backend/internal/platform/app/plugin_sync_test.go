package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type syncExecCall struct {
	sql  string
	args []any
}

func TestSyncFieldsFromManifest_CorePlugin(t *testing.T) {
	fields := syncFieldsFromManifest(pluginkit.Manifest{
		ID:          "auth",
		Title:       "Authentication",
		Description: "Auth and RBAC",
		Version:     "2.0.0",
		Core:        true,
	})
	if !fields.isCore || fields.code != "auth" || fields.version != "2.0.0" {
		t.Fatalf("unexpected fields: %+v", fields)
	}
}

func TestSyncFieldsFromManifest_AliasedFinance(t *testing.T) {
	fields := syncFieldsFromManifest(pluginkit.Manifest{
		ID:    "finance",
		Title: "Finance",
		Core:  true,
	})
	if fields.code != "accounting" {
		t.Fatalf("expected accounting code, got %q", fields.code)
	}
}

func TestSyncFieldsFromManifest_AliasedPlatformAdmin(t *testing.T) {
	fields := syncFieldsFromManifest(pluginkit.Manifest{
		ID:    "platform_admin_entities",
		Title: "Platform Admin",
		Core:  false,
	})
	if fields.code != "platform_admin" {
		t.Fatalf("expected platform_admin code, got %q", fields.code)
	}
}

func TestSyncPluginManifestsToDB_EmptyManifestSetSkipsDB(t *testing.T) {
	pool := &mockPool{
		queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			t.Fatal("empty manifest sync should not query")
			return nil, nil
		},
		execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			t.Fatal("empty manifest sync should not exec")
			return pgconn.NewCommandTag(""), nil
		},
	}
	if err := syncPluginManifestsToDB(context.Background(), pool, nil); err != nil {
		t.Fatalf("syncPluginManifestsToDB: %v", err)
	}
	if err := syncPluginManifestsToDB(context.Background(), pool, []pluginkit.Manifest{}); err != nil {
		t.Fatalf("syncPluginManifestsToDB: %v", err)
	}
}

func TestSyncPluginManifestsToDB_UpsertIncludesIsCore(t *testing.T) {
	var execCalls []syncExecCall
	pool := &mockPool{
		queryRowFunc: func(ctx context.Context, sql string, args ...any) pgx.Row {
			return mockRow{
				scanFunc: func(dest ...any) error {
					if strings.Contains(sql, "SELECT is_core") {
						if b, ok := dest[0].(*bool); ok {
							*b = false
						}
					}
					return nil
				},
			}
		},
		execFunc: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			execCalls = append(execCalls, syncExecCall{sql: sql, args: args})
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	manifests := []pluginkit.Manifest{
		{ID: "crm", Title: "CRM", Version: "1.0.0", Core: false, EnabledByDefault: true},
		{ID: "auth", Title: "Authentication", Version: "1.0.0", Core: true},
		{ID: "finance", Title: "Finance", Core: true},
		{ID: "platform_admin_entities", Title: "Platform Admin", Version: "1.0.0", Core: false},
	}
	if err := syncPluginManifestsToDB(context.Background(), pool, manifests); err != nil {
		t.Fatalf("syncPluginManifestsToDB: %v", err)
	}
	if len(execCalls) < 4 {
		t.Fatalf("expected at least 4 exec calls, got %d", len(execCalls))
	}

	var crmIsCore, authIsCore *bool
	for _, call := range execCalls {
		if strings.Contains(call.sql, "INSERT INTO modules") {
			if len(call.args) >= 6 {
				code, _ := call.args[1].(string)
				isCore, _ := call.args[5].(bool)
				switch code {
				case "crm":
					v := isCore
					crmIsCore = &v
				case "auth":
					v := isCore
					authIsCore = &v
				}
			}
		}
		if strings.Contains(call.sql, "UPDATE modules") && len(call.args) >= 5 {
			code, _ := call.args[0].(string)
			isCore, _ := call.args[4].(bool)
			if code == "accounting" && !isCore {
				t.Fatalf("finance alias should sync is_core=true onto accounting row")
			}
			if code == "platform_admin" {
				// Aliased plugin updates the seed catalogue row, not a separate plugin id row.
				if isCore {
					t.Fatal("platform admin alias should sync is_core=false onto platform_admin row")
				}
			}
		}
	}
	if crmIsCore == nil || *crmIsCore {
		t.Fatal("crm should upsert with is_core=false")
	}
	if authIsCore == nil || !*authIsCore {
		t.Fatal("auth should upsert with is_core=true")
	}
}

func TestModuleSyncStore_AliasedModuleRestoresTombstonedCatalogueRow(t *testing.T) {
	var execCalls []syncExecCall
	pool := &mockPool{
		execFunc: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			execCalls = append(execCalls, syncExecCall{sql: sql, args: args})
			if strings.Contains(sql, "UPDATE modules SET") {
				return pgconn.NewCommandTag("UPDATE 0"), nil
			}
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}

	fields := syncFieldsFromManifest(pluginkit.Manifest{
		ID:      "finance",
		Title:   "Finance",
		Version: "1.0.0",
		Core:    true,
	})
	if err := (moduleSyncStore{db: pool}).updateAliasedModuleRow(context.Background(), "finance", fields, nil); err != nil {
		t.Fatalf("updateAliasedModuleRow: %v", err)
	}

	if len(execCalls) != 2 {
		t.Fatalf("expected active update then tombstone restore, got %d calls", len(execCalls))
	}
	if !strings.Contains(execCalls[0].sql, "UPDATE modules SET") {
		t.Fatalf("first call should update alias row, got %s", execCalls[0].sql)
	}
	if !strings.Contains(execCalls[1].sql, "deleted_at = NULL") {
		t.Fatalf("second call should restore the latest catalogue row, got %s", execCalls[1].sql)
	}
}

func TestModuleSyncStore_AliasedModuleUpsertsWhenNoCatalogueRowExists(t *testing.T) {
	var execCalls []syncExecCall
	pool := &mockPool{
		execFunc: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			execCalls = append(execCalls, syncExecCall{sql: sql, args: args})
			if strings.Contains(sql, "INSERT INTO modules") {
				return pgconn.NewCommandTag("INSERT 1"), nil
			}
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	}

	fields := syncFieldsFromManifest(pluginkit.Manifest{
		ID:      "finance",
		Title:   "Finance",
		Version: "1.0.0",
		Core:    true,
	})
	if err := (moduleSyncStore{db: pool}).updateAliasedModuleRow(context.Background(), "finance", fields, nil); err != nil {
		t.Fatalf("updateAliasedModuleRow: %v", err)
	}

	if len(execCalls) != 3 {
		t.Fatalf("expected active update, tombstone restore, then insert, got %d calls", len(execCalls))
	}
	if !strings.Contains(execCalls[2].sql, "INSERT INTO modules") {
		t.Fatalf("third call should insert missing alias row, got %s", execCalls[2].sql)
	}
}

func TestLoadExistingCoreFlags_SkipsNullAndEmptyCodes(t *testing.T) {
	var gotSQL string
	pool := &mockPool{
		queryFunc: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			gotSQL = sql
			return nil, nil
		},
	}
	out, err := (moduleSyncStore{db: pool}).loadExistingCoreFlags(context.Background())
	if err != nil {
		t.Fatalf("loadExistingCoreFlags: %v", err)
	}
	if out == nil {
		t.Fatal("expected empty map, got nil")
	}
	if !strings.Contains(gotSQL, "code IS NOT NULL") || !strings.Contains(gotSQL, "code <> ''") {
		t.Fatalf("expected null/empty code filter in SQL, got %q", gotSQL)
	}
}

func TestModuleSyncStore_SyncManifestWrapsAliasedModuleError(t *testing.T) {
	pool := &mockPool{
		execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), errors.New("db write failed")
		},
	}

	err := (moduleSyncStore{db: pool}).syncManifest(context.Background(), pluginkit.Manifest{
		ID:      "finance",
		Title:   "Finance",
		Version: "1.0.0",
	}, nil)
	if err == nil {
		t.Fatal("expected syncManifest error")
	}
	if !strings.Contains(err.Error(), `sync plugin "finance" (module "accounting")`) {
		t.Fatalf("expected aliased module context, got %v", err)
	}
}

func TestTombstoneRemovedPluginsPreservesShellModules(t *testing.T) {
	var tombstoneCodes []string
	pool := &mockPool{
		execFunc: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if strings.Contains(sql, "UPDATE modules SET deleted_at") && len(args) == 1 {
				tombstoneCodes, _ = args[0].([]string)
			}
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	}
	if err := (moduleSyncStore{db: pool}).tombstoneRemovedPlugins(context.Background(), []pluginkit.Manifest{{ID: "sales"}}); err != nil {
		t.Fatalf("tombstoneRemovedPlugins: %v", err)
	}
	want := []string{
		"collaboration",
		"core",
		"knowledge_management",
		"onboarding",
		"operations",
		"sales",
		"settings",
		"settings_admin",
	}
	if len(tombstoneCodes) != len(want) {
		t.Fatalf("tombstone exclusion list = %v, want %v", tombstoneCodes, want)
	}
	for i, code := range want {
		if tombstoneCodes[i] != code {
			t.Fatalf("tombstone exclusion list = %v, want %v", tombstoneCodes, want)
		}
	}
}

func TestActiveModuleCodesAreCanonicalDedupedAndSorted(t *testing.T) {
	got := activeModuleCodes([]pluginkit.Manifest{
		{ID: "sales"},
		{ID: "finance"},
		{ID: "platform_admin_entities"},
		{ID: "sales"},
	})
	want := []string{
		"accounting",
		"collaboration",
		"core",
		"knowledge_management",
		"onboarding",
		"operations",
		"platform_admin",
		"sales",
		"settings",
		"settings_admin",
	}
	if len(got) != len(want) {
		t.Fatalf("activeModuleCodes = %v, want %v", got, want)
	}
	for i, code := range want {
		if got[i] != code {
			t.Fatalf("activeModuleCodes = %v, want %v", got, want)
		}
	}
}
