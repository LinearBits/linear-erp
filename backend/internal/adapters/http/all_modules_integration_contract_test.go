package http_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/LinearBits/linear-erp/internal/modules/allimports"
	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const integrationTimeout = 30 * time.Second

type staticEnablementReader map[string]bool

func (r staticEnablementReader) EnabledPlugins(context.Context, string) (map[string]bool, error) {
	out := make(map[string]bool, len(r))
	for k, v := range r {
		out[k] = v
	}
	return out, nil
}

func (r staticEnablementReader) CompanyEnabledPlugins(context.Context, string, string) (map[string]bool, error) {
	return nil, nil
}

func TestAllModulesRuntimeManifestContractsHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)
	host, _, err := app.BootstrapPluginHostForTest(db)
	if err != nil {
		t.Fatalf("bootstrap plugin host: %v", err)
	}

	manifests := host.Manifests()
	if len(manifests) == 0 {
		t.Fatal("expected registered backend module manifests")
	}

	manifestByID := make(map[string]pluginkit.Manifest, len(manifests))
	for _, manifest := range manifests {
		manifestByID[manifest.ID] = manifest
		assertManifestRoutesResolveToOwner(t, host, manifest)
		assertManifestFunctionsResolveToOwner(t, host, manifest)
	}

	moduleDirs, err := filepath.Glob("../../modules/*")
	if err != nil {
		t.Fatalf("list backend module dirs: %v", err)
	}
	for _, moduleDir := range moduleDirs {
		module := filepath.Base(moduleDir)
		if skipBackendModuleDirectory(moduleDir, module) {
			continue
		}
		manifestID := module
		if _, ok := manifestByID[manifestID]; !ok {
			t.Errorf("module %q has no runtime plugin manifest", module)
		}
	}
}

func TestAllModulesTenantEnablementContractsHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)
	host, _, err := app.BootstrapPluginHostForTest(db)
	if err != nil {
		t.Fatalf("bootstrap plugin host: %v", err)
	}

	disabled := staticEnablementReader{}
	enabled := staticEnablementReader{}
	for _, manifest := range host.Manifests() {
		disabled[manifest.ID] = false
		enabled[manifest.ID] = true
	}

	for _, manifest := range host.Manifests() {
		t.Run(manifest.ID, func(t *testing.T) {
			disabledResult, err := host.IsEnabled(ctx, disabled, testutil.FlowTestTenantUUID, manifest.ID)
			if err != nil {
				t.Fatalf("disabled enablement check: %v", err)
			}
			if manifest.Core {
				if !disabledResult {
					t.Fatal("core plugin must remain enabled when tenant row says disabled")
				}
			} else if disabledResult {
				t.Fatal("non-core plugin must be disabled when tenant row says disabled")
			}

			enabledResult, err := host.IsEnabled(ctx, enabled, testutil.FlowTestTenantUUID, manifest.ID)
			if err != nil {
				t.Fatalf("enabled enablement check: %v", err)
			}
			if !enabledResult {
				t.Fatal("plugin must be enabled when tenant row says enabled")
			}
		})
	}
}

func TestAllModulesModuleCatalogSyncedToDatabaseHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)
	host, _, err := app.BootstrapPluginHostForTest(db)
	if err != nil {
		t.Fatalf("bootstrap plugin host: %v", err)
	}

	for _, manifest := range host.Manifests() {
		var count int
		moduleCode := pluginkit.ModuleCodeFor(manifest.ID)
		err := db.QueryRow(ctx, `SELECT count(*) FROM modules WHERE code = $1 AND deleted_at IS NULL`, moduleCode).Scan(&count)
		if err != nil {
			t.Fatalf("query module catalog for %q: %v", moduleCode, err)
		}
		if count != 1 {
			t.Errorf("module catalog rows for %q = %d, want 1", moduleCode, count)
		}
	}
}

func assertManifestRoutesResolveToOwner(t *testing.T, host *pluginkit.Host, manifest pluginkit.Manifest) {
	t.Helper()
	for _, route := range append(append([]string{}, manifest.Routes...), manifest.PublicRoutes...) {
		probe := concreteRouteProbe(route)
		owner, ok := host.RouteOwner(probe)
		if !ok {
			t.Errorf("route %q from plugin %q has no route owner", route, manifest.ID)
			continue
		}
		if owner != manifest.ID {
			t.Errorf("route %q owner=%q, want %q", route, owner, manifest.ID)
		}
	}
}

func assertManifestFunctionsResolveToOwner(t *testing.T, host *pluginkit.Host, manifest pluginkit.Manifest) {
	t.Helper()
	for _, fn := range manifest.Functions {
		owner, ok := host.FunctionOwner(fn)
		if !ok {
			t.Errorf("function %q from plugin %q has no function owner", fn, manifest.ID)
			continue
		}
		if owner != manifest.ID {
			t.Errorf("function %q owner=%q, want %q", fn, owner, manifest.ID)
		}
	}
}

func concreteRouteProbe(route string) string {
	parts := strings.Split(route, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			parts[i] = "test-id"
		}
	}
	return strings.Join(parts, "/")
}

func skipBackendModuleDirectory(path, module string) bool {
	if module == "_template" || module == "allimports" {
		return true
	}
	info, err := os.Stat(path)
	if err != nil {
		return true
	}
	return !info.IsDir()
}
