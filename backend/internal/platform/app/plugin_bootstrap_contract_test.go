package app

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestRegisteredManifests_NoDuplicatePluginIDs(t *testing.T) {
	seen := make(map[string]struct{})
	for _, m := range pluginkit.All() {
		if _, dup := seen[m.ID]; dup {
			t.Fatalf("duplicate plugin id %q in registered manifests", m.ID)
		}
		seen[m.ID] = struct{}{}
	}
	for id, err := range pluginkit.Failed() {
		if err != nil && strings.Contains(err.Error(), "duplicate plugin id") {
			t.Fatalf("registry recorded duplicate id %q: %v", id, err)
		}
	}
}

func TestPluginHostFromRegisteredManifests_DeterministicOrder(t *testing.T) {
	var first []string
	for i := 0; i < 3; i++ {
		host, err := pluginkit.NewHost(pluginkit.All())
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		order := host.Order()
		if i == 0 {
			first = append([]string(nil), order...)
			continue
		}
		if len(order) != len(first) {
			t.Fatalf("run %d: order length %d != %d", i, len(order), len(first))
		}
		for j := range order {
			if order[j] != first[j] {
				t.Fatalf("run %d: order diverged at %d: %q vs %q", i, j, order[j], first[j])
			}
		}
	}
}

func TestBootstrapPlugins_NilPoolSkipsDatabaseSync(t *testing.T) {
	host, reader, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), nil, pluginkit.DefaultRegistry(), entityregistry.NewRegistry())
	if err != nil {
		t.Fatalf("bootstrapPluginsWithRegistryAndEntities: %v", err)
	}
	if host == nil {
		t.Fatal("expected host")
	}
	if reader != nil {
		t.Fatal("expected nil enablement reader when pool is nil")
	}
}

func TestBootstrapPlugins_EntityRegistryScopedToInjection(t *testing.T) {
	pluginReg := pluginkit.NewRegistry()
	pluginReg.Register(pluginkit.New("scoped_ent").
		Title("Scoped Entity Plugin").
		Entity("ScopedEntity", "scoped_entities").
		Build())

	isolated := entityregistry.NewRegistry()
	host, _, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), nil, pluginReg, isolated)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	if host == nil {
		t.Fatal("expected host")
	}
	if _, ok := isolated.Get("ScopedEntity"); !ok {
		t.Fatal("expected ScopedEntity wired into injected entity registry")
	}
}

func TestBootstrapPlugins_SmokeNilPool(t *testing.T) {
	if err := BootstrapPluginsForTest(); err != nil {
		t.Fatalf("BootstrapPluginsForTest: %v", err)
	}
}

func TestBootstrapPlugins_WithPoolCreatesCachingReader(t *testing.T) {
	host, reader, err := bootstrapPlugins(context.Background(), &mockPool{})
	if err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}
	if host == nil {
		t.Fatal("expected host")
	}
	if reader == nil {
		t.Fatal("expected caching enablement reader when pool is non-nil")
	}
	if _, ok := reader.(*pluginkit.CachingEnablementReader); !ok {
		t.Fatalf("expected CachingEnablementReader, got %T", reader)
	}
}

func TestBootstrapPlugins_SmokeRegistersSyncsAndCreatesReader(t *testing.T) {
	pluginReg := pluginkit.NewRegistry()
	pluginReg.Register(pluginkit.New("smoke_plugin").
		Title("Smoke Plugin").
		Routes("/smoke").
		Functions("smokeFunction").
		Build())

	var execCalls []syncExecCall
	pool := &mockPool{
		execFunc: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			execCalls = append(execCalls, syncExecCall{sql: sql, args: args})
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}

	host, reader, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), pool, pluginReg, entityregistry.NewRegistry())
	if err != nil {
		t.Fatalf("bootstrapPluginsWithRegistryAndEntities: %v", err)
	}
	if _, ok := host.Get("smoke_plugin"); !ok {
		t.Fatal("expected smoke_plugin in host")
	}
	if reader == nil {
		t.Fatal("expected enablement reader")
	}

	var sawUpsert, sawTombstone bool
	for _, call := range execCalls {
		if strings.Contains(call.sql, "INSERT INTO modules") && len(call.args) >= 2 && call.args[1] == "smoke_plugin" {
			sawUpsert = true
		}
		if strings.Contains(call.sql, "UPDATE modules SET deleted_at") {
			sawTombstone = true
		}
	}
	if !sawUpsert {
		t.Fatalf("expected module upsert for smoke_plugin; calls=%v", execCalls)
	}
	if !sawTombstone {
		t.Fatalf("expected tombstone sync call; calls=%v", execCalls)
	}
}
