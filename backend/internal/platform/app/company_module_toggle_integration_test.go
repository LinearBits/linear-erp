//go:build integration

package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestWorkspaceModuleSelectionAndBootstrap(t *testing.T) {
	testutil.RequireIntegrationDB(t)
	ctx := t.Context()
	pool := testutil.OpenIntegrationPool(t, ctx)
	host, reader, err := bootstrapPlugins(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := syncPluginManifestsToDB(ctx, pool, host.Manifests()); err != nil {
		t.Fatal(err)
	}
	repo := systemrepo.NewRepository(pool)
	bootstrap := newBootstrapHandler(pool, host, reader, nil)
	optional := pluginkit.OptionalShopModuleCodes()
	if len(optional) < 2 || !slices.Contains(optional, "loyalty") {
		t.Fatalf("expected the installed optional apps, got %v", optional)
	}
	for _, tc := range []struct {
		name      string
		selection []string
	}{
		{name: "all by default"},
		{name: "explicitly none", selection: []string{}},
		{name: "only loyalty", selection: []string{"loyalty"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tenantID, companyID := uuid.NewString(), uuid.NewString()
			testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Workspace module test", "Store")
			t.Cleanup(func() {
				for _, query := range []string{
					"DELETE FROM tenant_modules WHERE tenant_id = $1",
					"DELETE FROM tax_zones WHERE tenant_id = $1",
					"DELETE FROM companies WHERE tenant_id = $1",
					"DELETE FROM tenants WHERE id = $1",
				} {
					if _, err := pool.Exec(ctx, query, tenantID); err != nil {
						t.Error(err)
					}
				}
			})
			if err := repo.EnableStarterTenantModules(ctx, tenantID, tc.selection, ""); err != nil {
				t.Fatal(err)
			}
			if err := repo.SeedCoreTenantModules(ctx, tenantID, ""); err != nil {
				t.Fatal(err)
			}
			if err := repo.SeedCompanyModules(ctx, tenantID, companyID, ""); err != nil {
				t.Fatal(err)
			}
			var rows int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_modules
				WHERE tenant_id = $1 AND company_id IS NULL AND deleted_at IS NULL AND module_code = ANY($2)`,
				tenantID, optional).Scan(&rows); err != nil || rows != len(optional) {
				t.Fatalf("workspace has %d optional app rows, want %d: %v", rows, len(optional), err)
			}
			for _, member := range []tenant.Scope{
				{Role: "platform_admin"},
				{Role: "platform_admin", DelegatedPlatformOperator: true},
				{Role: "tenant_admin", PlatformOwner: true},
				{Role: "owner"},
				{Role: "admin"},
				{Role: "tenant_admin"},
				{Role: "company_admin"},
				{Role: "cashier"},
			} {
				member.TenantID, member.CompanyID = tenantID, companyID
				scoped := tenant.WithScope(ctx, member)
				summaries, err := bootstrap.loadPluginSummaries(scoped, tenantID, "tenant")
				if err != nil {
					t.Fatal(err)
				}
				apps := 0
				for _, module := range summaries {
					want := true
					if module.ShopRole == pluginkit.ShopRoleOptional {
						apps++
						want = tc.selection == nil || slices.Contains(tc.selection, pluginkit.ModuleCodeFor(module.ID))
					}
					if module.Enabled != want {
						t.Errorf("%s: %s enabled = %v, want %v", member.Role, module.ID, module.Enabled, want)
					}
				}
				if apps != len(optional) {
					t.Fatalf("%s: bootstrap listed %d optional apps, want %d", member.Role, apps, len(optional))
				}
			}
		})
	}
}

func TestCompanyModuleTogglePersistenceAndIsolation(t *testing.T) {
	testutil.RequireIntegrationDB(t)
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyA, companyB := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyA, "Shop module test", "Shop A")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyB, "Shop module test", "Shop B")
	host, reader, err := bootstrapPlugins(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := syncPluginManifestsToDB(ctx, pool, host.Manifests()); err != nil {
		t.Fatal(err)
	}
	repo := systemrepo.NewRepository(pool)
	for _, company := range []string{companyA, companyB} {
		if err := repo.SeedCompanyModules(ctx, tenantID, company, ""); err != nil {
			t.Fatal(err)
		}
	}
	var seeded []string
	var total int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(array_agg(m.code) FILTER (WHERE tm.enabled AND tm.status='active'), '{}'), count(*)
 FROM tenant_modules tm JOIN modules m ON m.id=tm.module_id
 WHERE tm.tenant_id=$1 AND tm.company_id=$2 AND tm.deleted_at IS NULL`, tenantID, companyA).Scan(&seeded, &total); err != nil || total == 0 || len(seeded) != total {
		t.Fatalf("new company active modules: %v (total %d): %v", seeded, total, err)
	}
	seedCodes := pluginkit.ShopCompanySeedEnabledModuleCodes()
	for _, code := range seeded {
		if !slices.Contains(seedCodes, code) {
			t.Fatalf("new company has an override for %q", code)
		}
	}
	handler := newPluginsHandler(host, reader, pool, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
	router := chi.NewRouter()
	router.Route("/plugins", handler.Mount)
	request := func(company, role, module string, enabled bool) *httptest.ResponseRecorder {
		body := `{"enabled":false}`
		if enabled {
			body = `{"enabled":true}`
		}
		req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/"+module, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: company, Role: role}))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	check := func(company string, want bool) {
		t.Helper()
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: company, Role: "cashier"})
		enabled, err := host.IsModuleEnabled(scoped, reader, tenantID, "scheduling")
		if err != nil || enabled != want {
			t.Fatalf("company=%s enabled=%v want=%v err=%v", company, enabled, want, err)
		}
		bootstrap := newBootstrapHandler(pool, host, reader, nil)
		summaries, err := bootstrap.loadPluginSummaries(scoped, tenantID, "tenant")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, module := range summaries {
			if module.ID == "scheduling" {
				found = true
				if module.Enabled != want || module.Core {
					t.Fatalf("bootstrap disagrees: %+v", module)
				}
			} else if !module.Enabled {
				t.Fatalf("company %s has %q off by default", company, module.ID)
			}
		}
		if !found {
			t.Fatal("scheduling missing from catalog")
		}
		// Scheduling has no REST routes; its functions are gated on their
		// owning plugin by the function dispatcher.
		if owner, ok := host.FunctionOwner("publishSchedule"); !ok || owner != "scheduling" {
			t.Fatalf("publishSchedule owner=%q ok=%v", owner, ok)
		}
	}
	check(companyA, true)
	check(companyB, true)
	if response := request(companyA, "cashier", "scheduling", false); response.Code != http.StatusForbidden {
		t.Fatalf("cashier toggled modules: %d %s", response.Code, response.Body.String())
	}
	check(companyA, true)
	for _, enabled := range []bool{false, false, true, false, true, false} {
		response := request(companyA, "tenant_admin", "scheduling", enabled)
		if response.Code != http.StatusOK {
			t.Fatalf("toggle failed: %d %s", response.Code, response.Body.String())
		}
		check(companyA, enabled)
		check(companyB, true)
	}
	if err := repo.SeedCompanyModules(ctx, tenantID, companyA, ""); err != nil {
		t.Fatal(err)
	}
	check(companyA, false)
	check(companyB, true)
	if response := request(companyA, "tenant_admin", "scheduling", true); response.Code != http.StatusOK {
		t.Fatalf("re-enable failed: %d %s", response.Code, response.Body.String())
	}
	var switched []string
	if err := pool.QueryRow(ctx, `SELECT array_agg(action ORDER BY seq_id) FROM audit_logs
 WHERE tenant_id=$1 AND company_id=$2 AND entity_type='Module' AND entity_id='scheduling' AND severity='high'`, tenantID, companyA).Scan(&switched); err != nil {
		t.Fatal(err)
	}
	if want := []string{"disable", "enable", "disable", "enable", "disable", "enable"}; !slices.Equal(switched, want) {
		t.Fatalf("audit log says %v, want %v", switched, want)
	}
	if err := repo.SeedCompanyModules(ctx, tenantID, companyA, ""); err != nil {
		t.Fatal(err)
	}
	check(companyA, true)
	check(companyB, true)
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_modules WHERE tenant_id=$1 AND company_id=$2 AND module_code='scheduling' AND deleted_at IS NULL`, tenantID, companyA).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("expected one persisted company preference, got %d err=%v", rows, err)
	}
	if response := request(companyA, "tenant_admin", "inventory", false); response.Code != http.StatusForbidden {
		t.Fatalf("essential inventory disabled: %d", response.Code)
	}
}
