//go:build integration

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	workflowmodule "github.com/LinearBits/linear-erp/internal/modules/workflow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// packFixture is a company with its shop modules seeded, the plugin host over
// the integration database, and the company's administrator.
type packFixture struct {
	pool                *pgxpool.Pool
	host                *pluginkit.Host
	reader              pluginkit.EnablementReader
	deps                pluginkit.ServiceDeps
	tenantID, companyID string
	admin               context.Context
}

func newPackFixture(t *testing.T) packFixture {
	t.Helper()
	testutil.RequireIntegrationDB(t)
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Pack tenant", "Pack shop")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"receipt_templates", "workflows", "tenant_modules", "audit_logs", "tax_zones"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	host, reader, err := bootstrapPlugins(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := syncPluginManifestsToDB(ctx, pool, host.Manifests()); err != nil {
		t.Fatal(err)
	}
	if err := systemrepo.NewRepository(pool).SeedCompanyModules(ctx, tenantID, companyID, ""); err != nil {
		t.Fatal(err)
	}
	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	f := packFixture{
		pool: pool, host: host, reader: reader,
		deps:     depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, DB: pool, Config: testutil.Config(), TxMgr: postgres.NewTxManager(pool)}),
		tenantID: tenantID, companyID: companyID,
		admin: tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "pack-admin", Role: "tenant_admin"}),
	}
	handler := newPluginsHandler(host, reader, pool, nil, testAuthz)
	for _, id := range []string{"promotions", "loyalty"} {
		if w := postToggle(t, handler, id, `{"enabled":false}`, tenant.FromContext(f.admin)); w.Code != http.StatusOK {
			t.Fatalf("disable %s before applying the pack: %d %s", id, w.Code, w.Body.String())
		}
	}
	return f
}

// router serves the pack endpoints with modules wired, the edition letting
// tenants turn on the optional apps allow names.
func (f packFixture) router(allow []string, modules ...Module) chi.Router {
	handler := newPluginsHandler(f.host, f.reader, f.pool, nil, testAuthz).
		withTenantToggleAllowList(allow).
		withModules(modules)
	router := chi.NewRouter()
	router.Route("/plugins", handler.Mount)
	return router
}

// apply posts an apply of pack.retail as the company's administrator.
func (f packFixture) apply(router chi.Router) (packApplyResult, error) {
	req := httptest.NewRequest(http.MethodPost, "/plugins/packs/pack.retail/apply", strings.NewReader(`{"language":"en"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req.WithContext(f.admin))
	if w.Code != http.StatusOK {
		return packApplyResult{}, fmt.Errorf("apply = %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Data packApplyResult `json:"data"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &body)
	return body.Data, err
}

func (f packFixture) count(t *testing.T, query string) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), query, f.tenantID, f.companyID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func packStatuses(items []packItemResult) map[string]string {
	out := map[string]string{}
	for _, item := range items {
		out[item.ID] = item.Status
	}
	return out
}

// Applying the retail pack turns its optional apps on for the company (the
// essentials are on already), adds its receipt template as the company's
// default, and hands its rules and workflows to the module that installs
// them. A second apply finds everything in place.
func TestApplyIndustryPack_Integration(t *testing.T) {
	f := newPackFixture(t)
	sales := salesmodule.NewModule(salesservice.NewService(f.deps), f.deps)
	workflow, _ := f.host.Get("workflow")
	rules := &fakeInstaller{manifest: workflow, kind: industrypacks.KindLogic, outcome: industrypacks.Outcome{Status: industrypacks.StatusApplied}}
	flows := &fakeInstaller{manifest: workflow, kind: industrypacks.KindWorkflow, outcome: industrypacks.Outcome{Status: industrypacks.StatusApplied}}
	router := f.router([]string{"*"}, sales, rules, flows)

	first, err := f.apply(router)
	if err != nil {
		t.Fatal(err)
	}
	apps := packStatuses(first.Apps)
	for _, id := range []string{"promotions", "loyalty"} {
		if apps[id] != industrypacks.StatusApplied {
			t.Fatalf("optional app %s = %q, want applied (%+v)", id, apps[id], first.Apps)
		}
		if on, err := f.host.IsModuleEnabled(f.admin, f.reader, f.tenantID, id); err != nil || !on {
			t.Fatalf("%s is not on for the company: %v", id, err)
		}
	}
	for _, id := range []string{"pos", "inventory", "sales"} {
		if apps[id] != industrypacks.StatusAlreadyPresent {
			t.Fatalf("essential app %s = %q, want already present", id, apps[id])
		}
	}
	for id, got := range packStatuses(first.Bundles) {
		if got != industrypacks.StatusApplied {
			t.Fatalf("bundle %s = %q, want applied (%+v)", id, got, first.Bundles)
		}
	}
	if len(rules.installed) != 2 || len(flows.installed) != 4 {
		t.Fatalf("rules installed %v, workflows %v", rules.installed, flows.installed)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM receipt_templates WHERE tenant_id = $1 AND company_id = $2
		AND is_default AND is_active AND paper_size = '80'`); n != 1 {
		t.Fatalf("default thermal receipts = %d", n)
	}

	second, err := f.apply(router)
	if err != nil {
		t.Fatal(err)
	}
	for id, got := range packStatuses(second.Apps) {
		if got != industrypacks.StatusAlreadyPresent {
			t.Fatalf("second apply: app %s = %q", id, got)
		}
	}
	if got := packStatuses(second.Bundles)["doc.receipt.thermal"]; got != industrypacks.StatusAlreadyPresent {
		t.Fatalf("second apply: receipt = %q", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM receipt_templates WHERE tenant_id = $1 AND company_id = $2`); n != 1 {
		t.Fatalf("receipt templates after a second apply = %d", n)
	}
}

// slowInstaller installs its bundles slowly and records how many installs
// ever ran at once.
type slowInstaller struct {
	fakeInstaller
	running, most atomic.Int32
}

func (s *slowInstaller) InstallPackBundle(context.Context, industrypacks.Bundle, string) (industrypacks.Outcome, error) {
	n := s.running.Add(1)
	defer s.running.Add(-1)
	for {
		if m := s.most.Load(); n <= m || s.most.CompareAndSwap(m, n) {
			break
		}
	}
	time.Sleep(100 * time.Millisecond)
	return industrypacks.Outcome{Status: industrypacks.StatusApplied}, nil
}

// A double submit runs as two applies one after the other: the second finds
// the apps, the receipt template and the workflow (installed by the workflow
// module itself) the first made, instead of making them again.
func TestApplyIndustryPackDoubleSubmit_Integration(t *testing.T) {
	f := newPackFixture(t)
	sales := salesmodule.NewModule(salesservice.NewService(f.deps), f.deps)
	workflow, _ := f.host.Get("workflow")
	rules := &slowInstaller{fakeInstaller: fakeInstaller{manifest: workflow, kind: industrypacks.KindLogic}}
	router := f.router([]string{"*"}, sales, rules, workflowmodule.NewModule(f.deps))

	var wg sync.WaitGroup
	results := make([]packApplyResult, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = f.apply(router)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if most := rules.most.Load(); most != 1 {
		t.Fatalf("%d installs ran at once; the company's applies must not overlap", most)
	}
	for _, id := range []string{"promotions", "doc.receipt.thermal", "wf.low.stock.reorder"} {
		got := map[string]int{}
		for _, r := range results {
			statuses := packStatuses(append(r.Apps, r.Bundles...))
			got[statuses[id]]++
		}
		if got[industrypacks.StatusApplied] != 1 || got[industrypacks.StatusAlreadyPresent] != 1 {
			t.Fatalf("%s across the two applies = %v; want applied once, then already present", id, got)
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM receipt_templates WHERE tenant_id = $1 AND company_id = $2`); n != 1 {
		t.Fatalf("receipt templates = %d, want one", n)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM workflows WHERE tenant_id = $1 AND company_id = $2
		AND kind = 'automation' AND deleted_at IS NULL AND NOT enabled`); n != 4 {
		t.Fatalf("switched-off workflows = %d, want the 4 retail pack workflows once", n)
	}
}

// A rule for an app the company's plan leaves out is skipped with the reason,
// though workflow, which installs it, is on.
func TestApplyIndustryPackSkipsRulesForAppsLeftOff_Integration(t *testing.T) {
	f := newPackFixture(t)
	sales := salesmodule.NewModule(salesservice.NewService(f.deps), f.deps)
	workflow, _ := f.host.Get("workflow")
	installer := workflowmodule.NewModule(f.deps)
	rules := &fakeInstaller{manifest: workflow, kind: industrypacks.KindLogic,
		outcome: industrypacks.Outcome{Status: industrypacks.StatusApplied}}
	router := f.router([]string{"loyalty"}, sales, &appOf{fakeInstaller: rules, apps: installer}, installer)

	got, err := f.apply(router)
	if err != nil {
		t.Fatal(err)
	}
	if status := packStatuses(got.Apps)["promotions"]; status != industrypacks.StatusSkipped {
		t.Fatalf("promotions outside the plan = %q", status)
	}
	promotions, _ := f.host.Get("promotions")
	for _, b := range got.Bundles {
		switch b.ID {
		case "logic.promotions.stack":
			if b.Status != industrypacks.StatusSkipped || b.Reason != "the "+promotions.Title+" app is off" {
				t.Fatalf("promotions rule = %+v", b)
			}
		case "logic.pos.checkout.validate":
			if b.Status != industrypacks.StatusApplied {
				t.Fatalf("checkout rule = %+v", b)
			}
		}
	}
	if len(rules.installed) != 1 || rules.installed[0] != "logic.pos.checkout.validate" {
		t.Fatalf("rules installed %v, want only the checkout rule", rules.installed)
	}
}

// appOf is a fake rule installer that names the app each bundle works for as
// the workflow module does.
type appOf struct {
	*fakeInstaller
	apps industrypacks.Installer
}

func (a *appOf) PackBundleApp(b industrypacks.Bundle) string { return a.apps.PackBundleApp(b) }
