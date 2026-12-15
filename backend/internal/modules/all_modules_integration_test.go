//go:build integration

package modules_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	_ "github.com/LinearBits/linear-erp/internal/modules/allimports"
	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const backendModulesIntegrationTimeout = 30 * time.Second

type moduleEnablement map[string]bool

func (r moduleEnablement) EnabledPlugins(context.Context, string) (map[string]bool, error) {
	out := make(map[string]bool, len(r))
	for id, enabled := range r {
		out[id] = enabled
	}
	return out, nil
}

func (r moduleEnablement) CompanyEnabledPlugins(context.Context, string, string) (map[string]bool, error) {
	return nil, nil
}

func TestBackendModulesIntegration_RuntimeContracts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), backendModulesIntegrationTimeout)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)
	host, _, err := app.BootstrapPluginHostForTest(db)
	if err != nil {
		t.Fatalf("bootstrap plugin host: %v", err)
	}

	manifests := host.Manifests()
	if len(manifests) == 0 {
		t.Fatal("expected backend module manifests")
	}

	manifestByID := make(map[string]pluginkit.Manifest, len(manifests))
	for _, manifest := range manifests {
		manifestByID[manifest.ID] = manifest
		assertModuleRoutesOwned(t, host, manifest)
		assertModuleFunctionsOwned(t, host, manifest)
		assertModuleCatalogSynced(t, ctx, db, manifest)
	}

	moduleDirs, err := filepath.Glob("*")
	if err != nil {
		t.Fatalf("list backend modules: %v", err)
	}
	for _, moduleDir := range moduleDirs {
		module := filepath.Base(moduleDir)
		if skipModuleDirectory(moduleDir, module) {
			continue
		}
		if _, ok := manifestByID[module]; !ok {
			t.Errorf("backend module %q has no runtime plugin manifest", module)
		}
	}
}

func TestBackendModulesIntegration_TenantEnablement(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), backendModulesIntegrationTimeout)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)
	host, _, err := app.BootstrapPluginHostForTest(db)
	if err != nil {
		t.Fatalf("bootstrap plugin host: %v", err)
	}

	disabled := moduleEnablement{}
	enabled := moduleEnablement{}
	for _, manifest := range host.Manifests() {
		disabled[manifest.ID] = false
		enabled[manifest.ID] = true
	}

	for _, manifest := range host.Manifests() {
		t.Run(manifest.ID, func(t *testing.T) {
			gotDisabled, err := host.IsEnabled(ctx, disabled, testutil.FlowTestTenantUUID, manifest.ID)
			if err != nil {
				t.Fatalf("disabled check: %v", err)
			}
			if manifest.Core {
				if !gotDisabled {
					t.Fatal("core module must stay enabled")
				}
			} else if gotDisabled {
				t.Fatal("non-core module must be disabled by explicit tenant setting")
			}

			gotEnabled, err := host.IsEnabled(ctx, enabled, testutil.FlowTestTenantUUID, manifest.ID)
			if err != nil {
				t.Fatalf("enabled check: %v", err)
			}
			if !gotEnabled {
				t.Fatal("module must be enabled by explicit tenant setting")
			}
		})
	}
}

func assertModuleRoutesOwned(t *testing.T, host *pluginkit.Host, manifest pluginkit.Manifest) {
	t.Helper()
	for _, route := range append(append([]string{}, manifest.Routes...), manifest.PublicRoutes...) {
		owner, ok := host.RouteOwner(concreteModuleRoute(route))
		if !ok {
			t.Errorf("route %q from module %q has no owner", route, manifest.ID)
			continue
		}
		if owner != manifest.ID {
			t.Errorf("route %q owner=%q, want %q", route, owner, manifest.ID)
		}
	}
}

func assertModuleFunctionsOwned(t *testing.T, host *pluginkit.Host, manifest pluginkit.Manifest) {
	t.Helper()
	for _, fn := range manifest.Functions {
		owner, ok := host.FunctionOwner(fn)
		if !ok {
			t.Errorf("function %q from module %q has no owner", fn, manifest.ID)
			continue
		}
		if owner != manifest.ID {
			t.Errorf("function %q owner=%q, want %q", fn, owner, manifest.ID)
		}
	}
}

func assertModuleCatalogSynced(t *testing.T, ctx context.Context, db *pgxpool.Pool, manifest pluginkit.Manifest) {
	t.Helper()
	moduleCode := pluginkit.ModuleCodeFor(manifest.ID)
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM modules WHERE code = $1 AND deleted_at IS NULL`, moduleCode).Scan(&count); err != nil {
		t.Fatalf("query module catalog for %q: %v", moduleCode, err)
	}
	if count != 1 {
		t.Errorf("module catalog rows for %q = %d, want 1", moduleCode, count)
	}
}

func concreteModuleRoute(route string) string {
	parts := strings.Split(route, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			parts[i] = "test-id"
		}
	}
	return strings.Join(parts, "/")
}

func skipModuleDirectory(path, module string) bool {
	if module == "_template" || module == "allimports" {
		return true
	}
	info, err := os.Stat(path)
	if err != nil {
		return true
	}
	return !info.IsDir()
}
