package app

import (
	"bytes"
	"context"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func testPluginRegistry(manifests ...pluginkit.Manifest) *pluginkit.Registry {
	reg := pluginkit.NewRegistry()
	for _, m := range manifests {
		reg.Register(m)
	}
	return reg
}

func TestBootstrapPluginsWithRegistryAndEntities_DuplicateManifestRegistrationFails(t *testing.T) {
	reg := pluginkit.NewRegistry()
	reg.Register(pluginkit.New("dup_plugin").Title("Duplicate One").Build())
	reg.Register(pluginkit.New("dup_plugin").Title("Duplicate Two").Build())

	_, _, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), nil, reg, entityregistry.NewRegistry())
	if err == nil {
		t.Fatal("expected duplicate manifest registration to fail bootstrap")
	}
	if !strings.Contains(err.Error(), "failed manifest registration") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBootstrapPluginsWithRegistryAndEntities_NoPoolSkipsDBSyncAndUsesInjectedEntityRegistry(t *testing.T) {
	reg := testPluginRegistry(
		pluginkit.New("boot_entity_plugin").
			Title("Boot Entity Plugin").
			EntityWithPolicy("boot_entity_plugin_record", "boot_entity_plugin_records", pluginkit.FlagStandardIsolation).
			Build(),
	)
	customRegistry := entityregistry.NewRegistry()

	host, reader, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), nil, reg, customRegistry)
	if err != nil {
		t.Fatalf("bootstrapPluginsWithRegistryAndEntities: %v", err)
	}
	if host == nil {
		t.Fatal("expected host")
	}
	if reader != nil {
		t.Fatalf("expected nil enablement reader when pool is nil, got %T", reader)
	}
	if _, ok := customRegistry.Get("boot_entity_plugin_record"); !ok {
		t.Fatal("expected injected entity registry to receive manifest entity")
	}
	if _, ok := entityregistry.DefaultRegistry().Get("boot_entity_plugin_record"); ok {
		t.Fatal("default entity registry should not be mutated by injected bootstrap")
	}
}

func TestBootstrapPluginsWithRegistryAndEntities_DeterministicHostOrder(t *testing.T) {
	reg := testPluginRegistry(
		pluginkit.New("pos_boot").Title("POS Boot").DependsOn("sales_boot", "inventory_boot").Build(),
		pluginkit.New("inventory_boot").Title("Inventory Boot").DependsOn("catalog_boot").Build(),
		pluginkit.New("sales_boot").Title("Sales Boot").DependsOn("catalog_boot").Build(),
		pluginkit.New("catalog_boot").Title("Catalog Boot").Build(),
	)

	hostA, _, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), nil, reg, entityregistry.NewRegistry())
	if err != nil {
		t.Fatalf("first bootstrap: %v", err)
	}
	hostB, _, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), nil, reg, entityregistry.NewRegistry())
	if err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}

	if !reflect.DeepEqual(hostA.Order(), hostB.Order()) {
		t.Fatalf("expected deterministic host order, got %v vs %v", hostA.Order(), hostB.Order())
	}
}

func TestBootstrapPluginsWithRegistryAndEntities_LogsOneLoadedSummary(t *testing.T) {
	t.Setenv("POSTHOG_API_KEY", "")
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(logging.NewContextAttrsHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))))
	t.Cleanup(func() { slog.SetDefault(prev) })

	reg := testPluginRegistry(
		pluginkit.New("alpha_boot").Title("Alpha Boot").Build(),
		pluginkit.New("beta_boot").Title("Beta Boot").Build(),
	)
	if _, _, err := bootstrapPluginsWithRegistryAndEntities(context.Background(), nil, reg, entityregistry.NewRegistry()); err != nil {
		t.Fatalf("bootstrapPluginsWithRegistryAndEntities: %v", err)
	}

	logs := buf.String()
	if strings.Contains(logs, `"event":"server.pluginkit.loaded"`) {
		t.Fatalf("unexpected per-plugin loaded log: %s", logs)
	}
	if strings.Contains(logs, `"event":"server.plugins.registered"`) {
		t.Fatalf("registered order dump should not be info-level output: %s", logs)
	}
	if strings.Contains(logs, `"event":"observability.posthog.disabled"`) {
		t.Fatalf("disabled PostHog should not be info-level output: %s", logs)
	}
	if got := strings.Count(logs, `"event":"server.plugins.loaded"`); got != 1 {
		t.Fatalf("expected one loaded summary log, got %d: %s", got, logs)
	}
	if !strings.Contains(logs, `"count":2`) {
		t.Fatalf("expected loaded summary count: %s", logs)
	}
}
