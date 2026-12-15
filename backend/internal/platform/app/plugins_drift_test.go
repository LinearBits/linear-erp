package app

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// TestPluginEntityRegistryDrift cross-checks that every entity declared in a
// registered plugin manifest has a corresponding entry in the two parallel
// runtime registries the generic CRUD/lifecycle paths depend on:
//
//   - entityregistry.GetTableName(name) — required so resolveTable can find the
//     backing table; a miss makes the entity un-CRUD-able.
//   - entitypolicy.HasBehavior(name)    — required so DeleteStrategyFor and the
//     scope/lifecycle enforcement use the real declared traits instead of the
//     unsafe default fallback (tenant+company scoped, hard-deletable).
//
// The app package blank-imports every module, so pluginkit.All() and both
// registries are fully populated here. Canonical entity ownership collisions
// across different plugins fail the test; same-plugin legacy aliases are
// tolerated. Table/behavior gaps are summarized once (details only with -test.v).
func TestPluginEntityRegistryDrift(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	manifests := pluginkit.All()
	if len(manifests) == 0 {
		t.Fatal("pluginkit.All() returned no manifests; module init() registration did not run")
	}

	seen := make(map[string]string) // canonical entity -> owning plugin
	var (
		tableMisses    int
		behaviorMisses int
	)

	for _, m := range manifests {
		for _, e := range m.Entities {
			key := entitypolicy.NormalizeEntity(e.Name)
			if key == "" {
				t.Errorf("plugin %q declares an entity with an empty name", m.ID)
				continue
			}
			if owner, dup := seen[key]; dup && owner != m.ID {
				t.Errorf("DRIFT: entity %q declared by both plugin %q and %q", e.Name, owner, m.ID)
			} else {
				seen[key] = m.ID
			}

			if _, ok := entityregistry.GetTableName(e.Name); !ok {
				tableMisses++
				if testing.Verbose() {
					t.Logf("DRIFT: plugin %q entity %q has no entityregistry table mapping (GetTableName miss)", m.ID, e.Name)
				}
			} else if e.Table != "" && testing.Verbose() {
				if got, _ := entityregistry.GetTableName(e.Name); got != e.Table {
					t.Logf("DRIFT: plugin %q entity %q manifest table=%q but registry table=%q", m.ID, e.Name, e.Table, got)
				}
			}

			if !entitypolicy.HasBehavior(e.Name) {
				behaviorMisses++
				if testing.Verbose() {
					t.Logf("DRIFT: plugin %q entity %q has no registered Behavior (falls back to default scoping)", m.ID, e.Name)
				}
			}
		}
	}

	if tableMisses > 0 || behaviorMisses > 0 {
		t.Fatalf("checked %d distinct manifest entities: %d table-mapping misses, %d behavior misses (run with -test.v for details)",
			len(seen), tableMisses, behaviorMisses)
	}
	t.Logf("checked %d distinct manifest entities: no table or behavior drift", len(seen))
}

// TestPluginManifestEntitiesWithPolicyFlagsHaveBehavior ensures manifest
// entities that declare explicit policy flags (via EntityWithPolicy) also have
// a registered Behavior after bootstrap — those flags are load-bearing for CRUD.
func TestPluginManifestEntitiesWithPolicyFlagsHaveBehavior(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	var missing []string
	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			if e.PolicyFlags == 0 {
				continue
			}
			if !entitypolicy.HasBehavior(e.Name) {
				missing = append(missing, m.ID+":"+e.Name)
			}
		}
	}
	if len(missing) > 0 {
		t.Errorf("manifest entities with PolicyFlags missing Behavior: %v", missing)
	}
}

func TestPluginManifestTablesHaveSingleOwningPlugin(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	seen := make(map[string]string)
	var dupes []string
	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			table := strings.TrimSpace(e.Table)
			if table == "" {
				continue
			}
			if owner, ok := seen[table]; ok && owner != m.ID {
				dupes = append(dupes, table+" -> "+owner+", "+m.ID)
				continue
			}
			seen[table] = m.ID
		}
	}
	if len(dupes) > 0 {
		t.Fatalf("manifest tables declared by multiple plugins: %v", dupes)
	}
}

func TestPluginManifestSamePluginDuplicateTablesAreReviewed(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	entitiesByPluginTable := make(map[string]map[string][]string)
	for _, m := range pluginkit.All() {
		if entitiesByPluginTable[m.ID] == nil {
			entitiesByPluginTable[m.ID] = make(map[string][]string)
		}
		for _, e := range m.Entities {
			table := strings.TrimSpace(e.Table)
			if table == "" {
				continue
			}
			entitiesByPluginTable[m.ID][table] = append(entitiesByPluginTable[m.ID][table], e.Name)
		}
	}

	var unreviewed []string
	for pluginID, tables := range entitiesByPluginTable {
		for table, names := range tables {
			if len(names) < 2 {
				continue
			}
			canonical := make(map[string]struct{})
			for _, name := range names {
				canonical[entitypolicy.NormalizeEntity(name)] = struct{}{}
			}
			if len(canonical) > 1 {
				unreviewed = append(unreviewed, pluginID+":"+table+" -> "+strings.Join(names, ","))
			}
		}
	}
	if len(unreviewed) > 0 {
		t.Fatalf("same-plugin duplicate manifest tables missing alias review: %v", unreviewed)
	}
}

// TestArchivablePolicyFlagsMatchBehavior ensures FlagArchivable in manifests
// maps to Archivable=true in entitypolicy after bootstrap (DB archive columns
// are added by migration 000079 for archivable entity tables).
func TestArchivablePolicyFlagsMatchBehavior(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	var mismatches []string
	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			if e.PolicyFlags&pluginkit.FlagArchivable == 0 {
				continue
			}
			b := entitypolicy.GetBehavior(e.Name)
			if !b.Archivable {
				mismatches = append(mismatches, m.ID+":"+e.Name)
			}
		}
	}
	if len(mismatches) > 0 {
		t.Errorf("FlagArchivable entities without Archivable behavior: %v", mismatches)
	}
}

func TestPluginManifestLifecycleFlagsMatchSchemaColumns(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	schemaColumns := loadSchemaColumnsForTest(t)
	checks := []struct {
		flag    uint32
		name    string
		columns []string
	}{
		{pluginkit.FlagArchivable, "FlagArchivable", []string{"archived", "archived_at"}},
		{pluginkit.FlagVoidable, "FlagVoidable", []string{"voided", "voided_at"}},
		{pluginkit.FlagSoftDeletable, "FlagSoftDeletable", []string{"deleted_at"}},
	}

	var missing []string
	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			if e.Table == "" {
				continue
			}
			cols := schemaColumns[e.Table]
			if cols == nil {
				continue
			}
			for _, chk := range checks {
				if e.PolicyFlags&chk.flag == 0 {
					continue
				}
				for _, col := range chk.columns {
					if !cols[col] {
						missing = append(missing, m.ID+":"+e.Name+" "+e.Table+" "+chk.name+" missing "+col)
					}
				}
			}
		}
	}

	if len(missing) > 0 {
		t.Fatalf("manifest lifecycle flags without backing schema columns: %v", missing)
	}
}

func loadSchemaColumnsForTest(t *testing.T) map[string]map[string]bool {
	t.Helper()
	return schemasql.Columns(t)
}
