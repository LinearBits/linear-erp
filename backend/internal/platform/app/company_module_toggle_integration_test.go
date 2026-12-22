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
	var optionalOn []string
	var optionalTotal int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(array_agg(m.code) FILTER (WHERE tm.enabled AND tm.status='active'), '{}'), count(*)
 FROM tenant_modules tm JOIN modules m ON m.id=tm.module_id
 WHERE tm.tenant_id=$1 AND tm.company_id=$2 AND NOT m.is_core`, tenantID, companyA).Scan(&optionalOn, &optionalTotal); err != nil || optionalTotal == 0 {
		t.Fatalf("new company optional modules: %v (total %d): %v", optionalOn, optionalTotal, err)
	}
	// Only the default-on optional apps (tips) start enabled.
	for _, code := range optionalOn {
		if !pluginkit.ShopCompanyModuleSeedEnabled(code) {
			t.Fatalf("new company enabled optional module %q", code)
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
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: company, Role: "tenant_admin"})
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
			}
		}
		if !found {
			t.Fatal("scheduling missing from catalogue")
		}
		// Scheduling has no REST routes; its functions are gated on their
		// owning plugin by the function dispatcher.
		if owner, ok := host.FunctionOwner("publishSchedule"); !ok || owner != "scheduling" {
			t.Fatalf("publishSchedule owner=%q ok=%v", owner, ok)
		}
	}
	check(companyA, false)
	check(companyB, false)
	if response := request(companyA, "cashier", "scheduling", true); response.Code != http.StatusForbidden {
		t.Fatalf("cashier toggled modules: %d %s", response.Code, response.Body.String())
	}
	for _, enabled := range []bool{true, true, false, true, false} {
		response := request(companyA, "tenant_admin", "scheduling", enabled)
		if response.Code != http.StatusOK {
			t.Fatalf("toggle failed: %d %s", response.Code, response.Body.String())
		}
		check(companyA, enabled)
		check(companyB, false)
	}
	if response := request(companyA, "tenant_admin", "scheduling", true); response.Code != http.StatusOK {
		t.Fatalf("re-enable failed: %d %s", response.Code, response.Body.String())
	}
	// Each switch leaves one entry; the repeated "on" changed nothing and leaves none.
	var switched []string
	if err := pool.QueryRow(ctx, `SELECT array_agg(action ORDER BY seq_id) FROM audit_logs
 WHERE tenant_id=$1 AND company_id=$2 AND entity_type='Module' AND entity_id='scheduling' AND severity='high'`, tenantID, companyA).Scan(&switched); err != nil {
		t.Fatal(err)
	}
	if want := []string{"enable", "disable", "enable", "disable", "enable"}; !slices.Equal(switched, want) {
		t.Fatalf("audit log says %v, want %v", switched, want)
	}
	if err := repo.SeedCompanyModules(ctx, tenantID, companyA, ""); err != nil {
		t.Fatal(err)
	}
	check(companyA, true)
	check(companyB, false)
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_modules WHERE tenant_id=$1 AND company_id=$2 AND module_code='scheduling' AND deleted_at IS NULL`, tenantID, companyA).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("expected one persisted company preference, got %d err=%v", rows, err)
	}
	if response := request(companyA, "tenant_admin", "inventory", false); response.Code != http.StatusForbidden {
		t.Fatalf("essential inventory disabled: %d", response.Code)
	}
}
