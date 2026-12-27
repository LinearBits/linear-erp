package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	workflowmodule "github.com/LinearBits/linear-erp/internal/modules/workflow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// fakeInstaller is a module that installs one bundle kind for app (its own
// when empty), returning outcome or err.
type fakeInstaller struct {
	pluginkit.NoOpMethods
	manifest  pluginkit.Manifest
	kind      string
	app       string
	outcome   industrypacks.Outcome
	err       error
	installed []string
}

func (f *fakeInstaller) Name() string                              { return f.manifest.ID }
func (f *fakeInstaller) RegisterRoutes(any)                        {}
func (f *fakeInstaller) Manifest() pluginkit.Manifest              { return f.manifest }
func (f *fakeInstaller) PackBundleKinds() []string                 { return []string{f.kind} }
func (f *fakeInstaller) PackBundleApp(industrypacks.Bundle) string { return f.app }
func (f *fakeInstaller) InstallPackBundle(_ context.Context, b industrypacks.Bundle, _ string) (industrypacks.Outcome, error) {
	f.installed = append(f.installed, b.ID)
	return f.outcome, f.err
}

func packTestHost(t *testing.T) *pluginkit.Host {
	t.Helper()
	ids := map[string]bool{}
	var manifests []pluginkit.Manifest
	for _, p := range industrypacks.All().Packs {
		for _, id := range p.RequiredModules {
			if !ids[id] {
				ids[id] = true
				manifests = append(manifests, pluginkit.Manifest{ID: id, Title: "App " + id, Version: "1.0.0"})
			}
		}
	}
	manifests = append(manifests, pluginkit.Manifest{ID: "workflow", Title: "Workflow Automation", Version: "1.0.0"})
	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatal(err)
	}
	return host
}

func onlyEnabled(ids ...string) *mockEnablementReader {
	return &mockEnablementReader{enabledPluginsFunc: func(context.Context, string) (map[string]bool, error) {
		out := map[string]bool{}
		for _, id := range ids {
			out[id] = true
		}
		return out, nil
	}}
}

func TestPluginsHandler_ListPacks(t *testing.T) {
	handler := newPluginsHandler(packTestHost(t), onlyEnabled("loyalty"), nil, nil, testAuthz)
	r := chi.NewRouter()
	r.Route("/plugins", handler.Mount)
	req := httptest.NewRequest(http.MethodGet, "/plugins/packs", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list = %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Data struct {
			Packs []packListing `json:"packs"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data.Packs) != len(industrypacks.All().Packs) {
		t.Fatalf("packs = %d", len(body.Data.Packs))
	}
	for _, p := range body.Data.Packs {
		if len(p.Apps) == 0 || len(p.Bundles) == 0 {
			t.Fatalf("pack %s lists no apps or bundles", p.ID)
		}
		for _, a := range p.Apps {
			// Default apps and providers are on already; the reader turns on loyalty.
			m := pluginkit.Manifest{ID: a.ID}
			want := a.ID == "loyalty" || pluginkit.ShopModuleEnabledByDefault(m) || pluginkit.IsShopProvider(m)
			if a.Enabled != want || a.Title != "App "+a.ID {
				t.Fatalf("pack %s app %+v", p.ID, a)
			}
		}
	}
}

// Applying needs a company, an administrator and a pack that exists; those
// are refused before anything changes.
func TestPluginsHandler_ApplyPackRefusals(t *testing.T) {
	handler := newPluginsHandler(packTestHost(t), onlyEnabled(), &mockPool{}, nil, testAuthz)
	r := chi.NewRouter()
	r.Route("/plugins", handler.Mount)
	for name, tc := range map[string]struct {
		scope tenant.Scope
		pack  string
		want  int
	}{
		"cashier":      {tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"}, "pack.retail", http.StatusForbidden},
		"no company":   {tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"}, "pack.retail", http.StatusUnprocessableEntity},
		"unknown pack": {tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"}, "pack.nope", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodPost, "/plugins/packs/"+tc.pack+"/apply", nil)
		req = req.WithContext(tenant.WithScope(context.Background(), tc.scope))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body.String(), tc.want)
		}
	}
}

// A bundle goes to the module that installs its kind while that module is
// on; otherwise, or when the module refuses it, it is skipped with the reason.
func TestPluginsHandler_ApplyPackBundle(t *testing.T) {
	bundle, _ := industrypacks.All().Bundle("doc.receipt.thermal")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"})
	// An optional app owns the kind here, so it can be off.
	sales := &fakeInstaller{manifest: pluginkit.Manifest{ID: "loyalty", Title: "Loyalty"}, kind: industrypacks.KindReceiptTemplate,
		outcome: industrypacks.Outcome{Status: industrypacks.StatusApplied}}
	handler := newPluginsHandler(packTestHost(t), onlyEnabled("loyalty"), nil, nil, testAuthz).withModules([]Module{sales})

	got, err := handler.applyPackBundle(ctx, "t1", bundle, "ar")
	if err != nil || got.Status != industrypacks.StatusApplied || len(sales.installed) != 1 {
		t.Fatalf("installed = %+v, %v (%v)", got, err, sales.installed)
	}
	off := newPluginsHandler(packTestHost(t), onlyEnabled(), nil, nil, testAuthz).withModules([]Module{sales})
	if got, err := off.applyPackBundle(ctx, "t1", bundle, ""); err != nil || got.Status != industrypacks.StatusSkipped || got.Reason != "the App loyalty app is off" {
		t.Fatalf("sales off = %+v, %v", got, err)
	}
	workflow, _ := industrypacks.All().Bundle("wf.low.stock.reorder")
	if got, err := handler.applyPackBundle(ctx, "t1", workflow, ""); err != nil || got.Status != industrypacks.StatusSkipped {
		t.Fatalf("no installer = %+v, %v", got, err)
	}
	sales.outcome, sales.err = industrypacks.Outcome{}, apperr.Conflict("a receipt template with that name exists")
	if got, err := handler.applyPackBundle(ctx, "t1", bundle, ""); err != nil || got.Status != industrypacks.StatusSkipped || got.Reason == "" {
		t.Fatalf("refused = %+v, %v", got, err)
	}
	sales.err = errors.New("connection reset")
	if _, err := handler.applyPackBundle(ctx, "t1", bundle, ""); err == nil {
		t.Fatal("an install failure must fail the apply")
	}
}

// A bundle applies only while the app it works for is on, though the module
// installing it (workflow, always on) is: a promotions rule is skipped while
// promotions is off.
func TestPluginsHandler_ApplyPackBundleNeedsItsApp(t *testing.T) {
	bundle, _ := industrypacks.All().Bundle("logic.promotions.stack")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"})
	workflow := pluginkit.Manifest{ID: "workflow", Title: "Workflow Automation"}
	rules := &fakeInstaller{manifest: workflow, kind: industrypacks.KindLogic, app: "promotions",
		outcome: industrypacks.Outcome{Status: industrypacks.StatusApplied}}

	off := newPluginsHandler(packTestHost(t), onlyEnabled(), nil, nil, testAuthz).withModules([]Module{rules})
	if got, err := off.applyPackBundle(ctx, "t1", bundle, ""); err != nil || got.Status != industrypacks.StatusSkipped ||
		got.Reason != "the App promotions app is off" || len(rules.installed) != 0 {
		t.Fatalf("promotions off = %+v, %v (installed %v)", got, err, rules.installed)
	}
	on := newPluginsHandler(packTestHost(t), onlyEnabled("promotions"), nil, nil, testAuthz).withModules([]Module{rules})
	if got, err := on.applyPackBundle(ctx, "t1", bundle, ""); err != nil || got.Status != industrypacks.StatusApplied {
		t.Fatalf("promotions on = %+v, %v", got, err)
	}
	rules.app = "kitchen"
	if got, err := on.applyPackBundle(ctx, "t1", bundle, ""); err != nil || got.Status != industrypacks.StatusSkipped ||
		got.Reason != "this ERP build has no kitchen app" {
		t.Fatalf("unknown app = %+v, %v", got, err)
	}
}

// An apply holds the company's pack lock while it runs, and an app or bundle
// that fails is reported failed beside the ones that applied, instead of the
// apply failing with what it already changed unreported.
func TestPluginsHandler_ApplyPackReportsFailures(t *testing.T) {
	var locked []any
	pool := &mockPool{execFunc: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
		if strings.Contains(sql, "pg_advisory_xact_lock") && strings.Contains(sql, "industry-pack:") {
			locked = args
		}
		return pgconn.NewCommandTag(""), nil
	}}
	workflow := pluginkit.Manifest{ID: "workflow", Title: "Workflow Automation"}
	sales := &fakeInstaller{manifest: pluginkit.Manifest{ID: "sales", Title: "Sales"}, kind: industrypacks.KindReceiptTemplate,
		outcome: industrypacks.Outcome{Status: industrypacks.StatusApplied}}
	rules := &fakeInstaller{manifest: workflow, kind: industrypacks.KindLogic, err: errors.New("connection reset")}
	flows := &fakeInstaller{manifest: workflow, kind: industrypacks.KindWorkflow, outcome: industrypacks.Outcome{Status: industrypacks.StatusApplied}}
	handler := newPluginsHandler(packTestHost(t), onlyEnabled("promotions", "loyalty"), pool, nil, testAuthz).
		withModules([]Module{sales, rules, flows})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	catalog := industrypacks.All()
	pack, _ := catalog.Pack("pack.retail")

	got, err := handler.applyPack(ctx, catalog, pack, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(locked, []any{"t1", "c1"}) {
		t.Fatalf("pack lock taken with %v, want the company's", locked)
	}
	for _, app := range got.Apps {
		if app.Status != industrypacks.StatusAlreadyPresent {
			t.Fatalf("app %+v", app)
		}
	}
	want := map[string]string{
		"doc.receipt.thermal":         industrypacks.StatusApplied,
		"logic.pos.checkout.validate": industrypacks.StatusFailed,
		"logic.promotions.stack":      industrypacks.StatusFailed,
		"wf.low.stock.reorder":        industrypacks.StatusApplied,
		"wf.low.stock.auto.po":        industrypacks.StatusApplied,
		"wf.pos.cash.check":           industrypacks.StatusApplied,
		"wf.return.refund.review":     industrypacks.StatusApplied,
	}
	if len(got.Bundles) != len(want) {
		t.Fatalf("bundles = %+v", got.Bundles)
	}
	for _, b := range got.Bundles {
		if b.Status != want[b.ID] || (b.Status == industrypacks.StatusFailed && (b.Reason == "" || strings.Contains(b.Reason, "connection"))) {
			t.Errorf("bundle %+v, want %s with a reason that does not leak the error", b, want[b.ID])
		}
	}
}

// Every bundle the shipped packs hold works for an app this ERP build has, as
// the module that installs it names it.
func TestShippedPackBundlesWorkForRegisteredApps(t *testing.T) {
	ids := map[string]bool{}
	for _, m := range pluginkit.DefaultRegistry().All() {
		ids[m.ID] = true
	}
	installers := []industrypacks.Installer{&workflowmodule.WorkflowModule{}, &salesmodule.SalesModule{}}
	for _, b := range industrypacks.All().Bundles {
		installed := false
		for _, in := range installers {
			if !slices.Contains(in.PackBundleKinds(), b.Kind) {
				continue
			}
			installed = true
			if app := in.PackBundleApp(b); app != "" && !ids[app] {
				t.Errorf("bundle %s works for %q, which this build has no app for", b.ID, app)
			}
		}
		if !installed {
			t.Errorf("no module installs bundle %s (%s)", b.ID, b.Kind)
		}
	}
}
