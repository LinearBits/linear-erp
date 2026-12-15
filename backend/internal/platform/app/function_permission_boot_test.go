package app

import (
	"os"
	"sort"
	"strings"
	"testing"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestRegisterModulesAndFunctions_AllRPCsHavePermissionPolicies mirrors the
// production wiring path (wireModuleServices → registerModulesAndFunctions,
// including commands.AttachToRegistry) and asserts every registered function
// RPC declares WithPermission or WithAllowAll (DEF-060).
func TestRegisterModulesAndFunctions_AllRPCsHavePermissionPolicies(t *testing.T) {
	funcRegistry := bootFunctionRegistryForTest(t)

	if err := adaptershttp.AssertFunctionRPCPolicies(funcRegistry); err != nil {
		t.Fatalf("AssertFunctionRPCPolicies: %v", err)
	}

	checks := []string{"provisionNewTenant"}
	if profile.HasSuite(suites.SuiteSupply) {
		checks = append(checks, "receivePurchaseOrder")
	}
	if profile.HasSuite(suites.SuitePeople) {
		checks = append(checks, "approvePayrollRun")
	}
	for _, fn := range checks {
		p, ok := funcRegistry.GetPermission(fn)
		if !ok || p.Resource == "" {
			t.Fatalf("expected explicit permission policy for %q", fn)
		}
	}
}

func TestRegisterModulesAndFunctions_ManifestFunctionsRegisteredOneByOne(t *testing.T) {
	funcRegistry := bootFunctionRegistryForTest(t)

	for _, manifest := range pluginkit.All() {
		manifest := manifest
		for _, fn := range manifest.Functions {
			fn := fn
			t.Run(manifest.ID+"/"+fn, func(t *testing.T) {
				if !funcRegistry.Has(fn) {
					t.Fatalf("manifest function %q from module %q is not registered", fn, manifest.ID)
				}
			})
		}
	}
}

func TestRegisterModulesAndFunctions_ManifestFunctionsHavePermissionsOneByOne(t *testing.T) {
	funcRegistry := bootFunctionRegistryForTest(t)

	for _, manifest := range pluginkit.All() {
		manifest := manifest
		for _, fn := range manifest.Functions {
			fn := fn
			t.Run(manifest.ID+"/"+fn, func(t *testing.T) {
				permission, ok := funcRegistry.GetPermission(fn)
				if !ok {
					t.Fatalf("manifest function %q from module %q is missing permission metadata", fn, manifest.ID)
				}
				if permission.AllowAll {
					return
				}
				if permission.Resource == "" || permission.Action == "" {
					t.Fatalf("manifest function %q from module %q has incomplete permission metadata: %+v", fn, manifest.ID, permission)
				}
			})
		}
	}
}

func TestRegisterModulesAndFunctions_ManifestFunctionNamesAreUniqueOneByOne(t *testing.T) {
	seen := make(map[string]string)

	for _, manifest := range pluginkit.All() {
		manifest := manifest
		for _, fn := range manifest.Functions {
			fn := fn
			t.Run(manifest.ID+"/"+fn, func(t *testing.T) {
				if strings.TrimSpace(fn) == "" {
					t.Fatalf("module %q declares a blank function name", manifest.ID)
				}
				if owner, ok := seen[fn]; ok {
					t.Fatalf("function %q is declared by both %q and %q", fn, owner, manifest.ID)
				}
				seen[fn] = manifest.ID
			})
		}
	}
}

func TestRegisterModulesAndFunctions_RegisteredFunctionsDeclaredInManifestOneByOne(t *testing.T) {
	funcRegistry := bootFunctionRegistryForTest(t)
	platformOwned := map[string]struct{}{
		"module_background_start": {},
		"module_shutdown":         {},
	}
	manifestOwners := make(map[string]string)
	for _, manifest := range pluginkit.All() {
		for _, fn := range manifest.Functions {
			manifestOwners[fn] = manifest.ID
		}
	}

	names := funcRegistry.Names()
	sort.Strings(names)
	for _, fn := range names {
		fn := fn
		t.Run(fn, func(t *testing.T) {
			if _, ok := platformOwned[fn]; ok {
				return
			}
			if owner := manifestOwners[fn]; owner == "" {
				t.Fatalf("registered function %q is not declared by any module manifest", fn)
			}
		})
	}
}

// Every manifest function's permission must exist in the plugin catalogue.
func TestRegisterModulesAndFunctions_ManifestFunctionPermissionsExistInCatalogueOneByOne(t *testing.T) {
	assertManifestFunctionPermissionsExistInCatalogueOneByOne(t, 0, len(sortedManifestFunctionCases()))
}

func assertManifestFunctionPermissionsExistInCatalogueOneByOne(t *testing.T, start, count int) {
	t.Helper()

	funcRegistry := bootFunctionRegistryForTest(t)
	cases := sortedManifestFunctionCases()
	end := start + count
	if len(cases) < end {
		t.Fatalf("expected at least %d manifest functions, got %d", end, len(cases))
	}
	permissions := pluginPermissionCatalogue()

	for _, tc := range cases[start:end] {
		tc := tc
		t.Run(tc.owner+"/"+tc.name, func(t *testing.T) {
			permission, ok := funcRegistry.GetPermission(tc.name)
			if !ok {
				t.Fatalf("manifest function %q from module %q is missing permission metadata", tc.name, tc.owner)
			}
			if permission.AllowAll {
				return
			}
			actions, ok := permissions[permission.Resource]
			if !ok {
				t.Fatalf("function %q from module %q uses undeclared permission resource %q", tc.name, tc.owner, permission.Resource)
			}
			if _, ok := actions[permission.Action]; !ok {
				t.Fatalf("function %q from module %q uses undeclared permission action %q on resource %q", tc.name, tc.owner, permission.Action, permission.Resource)
			}
		})
	}
}

type manifestFunctionCase struct {
	owner string
	name  string
}

func sortedManifestFunctionCases() []manifestFunctionCase {
	manifests := pluginkit.All()
	cases := make([]manifestFunctionCase, 0)
	for _, manifest := range manifests {
		for _, fn := range manifest.Functions {
			cases = append(cases, manifestFunctionCase{owner: manifest.ID, name: fn})
		}
	}
	sort.Slice(cases, func(i, j int) bool {
		if cases[i].owner == cases[j].owner {
			return cases[i].name < cases[j].name
		}
		return cases[i].owner < cases[j].owner
	})
	return cases
}

func pluginPermissionCatalogue() map[string]map[string]struct{} {
	permissions := make(map[string]map[string]struct{})
	for _, manifest := range pluginkit.All() {
		for _, permission := range manifest.Permissions {
			if permissions[permission.Resource] == nil {
				permissions[permission.Resource] = make(map[string]struct{})
			}
			for _, action := range permission.Actions {
				permissions[permission.Resource][action] = struct{}{}
			}
		}
	}
	return permissions
}

func bootFunctionRegistryForTest(t *testing.T) *functions.Registry {
	t.Helper()

	cfg := platformcfg.Config{
		AppEnv:          "development",
		JWTSecret:       "function-permission-boot-test-secret-min-32",
		EncryptionKey:   testutil.EncryptionKey,
		FileUploadDir:   os.TempDir(),
		FileUploadMaxMB: 10,
	}

	w, err := wireOfflineModuleServices(cfg)
	deps, services := w.deps, w.services
	if err != nil {
		t.Fatalf("wireModuleServices: %v", err)
	}

	_, funcRegistry, err := registerModulesAndFunctions(deps, services)
	if err != nil {
		t.Fatalf("registerModulesAndFunctions: %v", err)
	}

	return funcRegistry
}
