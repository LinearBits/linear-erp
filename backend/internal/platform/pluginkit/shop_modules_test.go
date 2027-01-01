package pluginkit

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type shopReader struct {
	tenants   map[string]map[string]bool
	companies map[string]map[string]bool
}

func (r shopReader) EnabledPlugins(_ context.Context, id string) (map[string]bool, error) {
	return r.tenants[id], nil
}
func (r shopReader) CompanyEnabledPlugins(_ context.Context, tenantID, companyID string) (map[string]bool, error) {
	return r.companies[tenantID+":"+companyID], nil
}

func TestCompanyModuleIsolation(t *testing.T) {
	host, err := NewHost([]Manifest{
		New("manufacturing").Title("Manufacturing").Core().Build(),
		New("inventory").Title("Inventory").Core().Build(),
		New("crm").Title("CRM").Build(),
		New("payroll").Title("Payroll").Build(),
		New("finance").Title("Finance").Core().Build(),
	})
	if err != nil {
		t.Fatal(err)
	}
	reader := shopReader{tenants: map[string]map[string]bool{"tenant-a": {"crm": true}}, companies: map[string]map[string]bool{
		"tenant-a:shop-a": {"manufacturing": true, "crm": false, "finance": false}, "tenant-a:shop-b": {"payroll": true},
	}}
	cases := []struct {
		tenantID, companyID, module string
		want                        bool
	}{
		{"tenant-a", "shop-a", "manufacturing", true},
		{"tenant-a", "shop-b", "manufacturing", false},
		{"tenant-b", "shop-a", "manufacturing", false},
		{"tenant-a", "shop-a", "crm", false},
		{"tenant-a", "shop-b", "crm", true},
		{"tenant-a", "shop-a", "inventory", true},
		{"tenant-a", "shop-a", "finance", true},
		{"tenant-a", "shop-b", "payroll", true},
		{"tenant-a", "", "crm", true},
	}
	for _, tc := range cases {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tc.tenantID, CompanyID: tc.companyID})
		got, err := host.IsModuleEnabled(ctx, reader, tc.tenantID, tc.module)
		if err != nil || got != tc.want {
			t.Errorf("%s/%s/%s got=%v err=%v want=%v", tc.tenantID, tc.companyID, tc.module, got, err, tc.want)
		}
	}
}

func TestShopDefaults(t *testing.T) {
	for _, id := range []string{"manufacturing", "loyalty", "giftcards", "promotions", "crm"} {
		manifest := Manifest{ID: id, Core: true, EnabledByDefault: true}
		if ShopModuleEnabledByDefault(manifest) {
			t.Errorf("optional app %s enabled by default", id)
		}
		if ShopRole(manifest) != ShopRoleOptional {
			t.Errorf("optional app %s role=%s", id, ShopRole(manifest))
		}
	}
	for _, id := range []string{"pos", "sales", "inventory", "customers", "returns", "finance", "tax", "purchasing", "receiving", "workflow", "reports", "hr"} {
		manifest := Manifest{ID: id, Core: true}
		if !ShopModuleEnabledByDefault(manifest) {
			t.Errorf("essential %s disabled", id)
		}
		if ShopRole(manifest) != ShopRoleEssential {
			t.Errorf("essential %s role=%s", id, ShopRole(manifest))
		}
	}
	for _, id := range []string{"auth", "catalog", "webhooks", "system"} {
		manifest := Manifest{ID: id, Core: true}
		if ShopRole(manifest) != ShopRoleProvider {
			t.Errorf("provider %s role=%s", id, ShopRole(manifest))
		}
		if ShopModuleEnabledByDefault(manifest) {
			t.Errorf("provider %s reported as a default-on app", id)
		}
	}
	// Apps that left the always-on system module stay on until an owner
	// turns them off.
	for _, id := range []string{"payroll", "collaboration", "knowledge"} {
		manifest := Manifest{ID: id}
		if !ShopModuleEnabledByDefault(manifest) || !IsShopDefaultOn(manifest) || ShopRole(manifest) != ShopRoleOptional {
			t.Errorf("default-on app %s: default=%v defaultOn=%v role=%s", id, ShopModuleEnabledByDefault(manifest), IsShopDefaultOn(manifest), ShopRole(manifest))
		}
	}
	if ShopModuleEnabledByDefault(Manifest{}) {
		t.Error("empty manifest must not be treated as a supported app")
	}
	if ShopRole(Manifest{}) != ShopRoleOptional {
		t.Error("empty manifest must not be essential or a provider")
	}
	if CanToggleShopModule(Manifest{ID: "inventory", Core: true}) {
		t.Error("essential inventory must not be toggleable")
	}
	if CanToggleShopModule(Manifest{ID: "finance", Core: true}) {
		t.Error("essential finance must not be toggleable")
	}
	if CanToggleShopModule(Manifest{ID: "workflow", Core: true}) {
		t.Error("essential workflow must not be toggleable")
	}
	if CanToggleShopModule(Manifest{ID: "reports", Core: true}) {
		t.Error("essential reports must not be toggleable")
	}
	if CanToggleShopModule(Manifest{ID: "catalog", Core: true}) {
		t.Error("provider catalog must not be toggleable")
	}
	payroll := Manifest{ID: "payroll"}
	if !ShopModuleEnabledByDefault(payroll) || !IsShopDefaultOn(payroll) || !CanToggleShopModule(payroll) {
		t.Error("payroll must start on for a new shop and stay a toggleable app")
	}
	if !ShopCompanyModuleSeedEnabled("payroll") {
		t.Error("payroll must be seeded on for a new company")
	}
	if !CanToggleShopModule(Manifest{ID: "manufacturing", Core: true}) {
		t.Error("optional manufacturing must stay toggleable even when Core")
	}
}

func TestShopTenantModuleSeedEnabled(t *testing.T) {
	for _, code := range []string{"pos", "accounting", "hr", "settings", "auth", "catalog", "billing", "core_dashboard", "ai", "templates", "webhooks"} {
		if !ShopTenantModuleSeedEnabled(code) {
			t.Errorf("%s should start on tenant-wide", code)
		}
	}
	for _, code := range []string{"loyalty", "giftcards", "promotions", "budgeting", "assets", "tips", "platform_admin"} {
		if ShopTenantModuleSeedEnabled(code) {
			t.Errorf("optional %s must start off tenant-wide", code)
		}
	}
}

func TestShopCompanyModuleSeedEnabled(t *testing.T) {
	for _, code := range []string{"pos", "inventory", "sales", "customers", "returns", "accounting", "tax", "settings", "onboarding", "purchasing", "receiving", "workflow", "reports", "hr"} {
		if !ShopCompanyModuleSeedEnabled(code) {
			t.Errorf("%s should be seeded on for a new shop", code)
		}
	}
	for _, code := range []string{"manufacturing", "crm"} {
		if ShopCompanyModuleSeedEnabled(code) {
			t.Errorf("%s should stay off until the company enables it", code)
		}
	}
	got := map[string]bool{}
	for _, code := range ShopCompanySeedEnabledModuleCodes() {
		got[code] = true
	}
	if !got["pos"] || !got["settings"] {
		t.Fatalf("seed codes missing essentials or settings: %v", got)
	}
	if got["manufacturing"] || got["crm"] {
		t.Fatalf("seed codes included optional apps: %v", got)
	}
	sorted := ShopCompanySeedEnabledModuleCodes()
	for i := 1; i < len(sorted); i++ {
		if sorted[i-1] >= sorted[i] {
			t.Fatalf("seed codes must be unique and sorted: %v", sorted)
		}
	}
}

// A capability resolves only when its provider is on as the apps list shows
// it: an optional app with no stored row is off even though its manifest is
// enabled by default, and on once the tenant or company turns it on.
func TestCheckProviderEnabledFollowsTheAppsList(t *testing.T) {
	host, err := NewHost([]Manifest{
		New("promotions").Title("Promotions").EnabledByDefault().Provides(Capability("promotions.lookup")).Build(),
		New("sales").Title("Sales").Requires(Capability("promotions.lookup")).Build(),
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := NewServiceRegistry()
	reg.Register("promotions.lookup", fakePortImpl{})
	reader := shopReader{
		tenants:   map[string]map[string]bool{"t-on": {"promotions": true}},
		companies: map[string]map[string]bool{"t-off:c-on": {"promotions": true}},
	}
	cases := []struct {
		tenantID, companyID string
		wantOn              bool
	}{
		{"t-off", "", false},
		{"t-off", "c-off", false},
		{"t-off", "c-on", true},
		{"t-on", "c-any", true},
	}
	for _, tc := range cases {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tc.tenantID, CompanyID: tc.companyID})
		err := CheckProviderEnabled(ctx, host, reader, reg, "promotions.lookup")
		if tc.wantOn && err != nil {
			t.Errorf("%s/%s: err = %v, want on", tc.tenantID, tc.companyID, err)
		}
		if !tc.wantOn && !errors.Is(err, ErrProviderDisabled) {
			t.Errorf("%s/%s: err = %v, want ErrProviderDisabled", tc.tenantID, tc.companyID, err)
		}
	}
}

func TestSystemTenantUnlocksOptionalModulesByDefault(t *testing.T) {
	host, err := NewHost([]Manifest{
		New("loyalty").Title("Loyalty").Build(),
		New("pos").Title("POS").Core().Build(),
	})
	if err != nil {
		t.Fatal(err)
	}
	reader := shopReader{
		tenants: map[string]map[string]bool{
			tenant.SystemTenantID: {},
			"customer-tenant":     {},
		},
	}
	sysCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenant.SystemTenantID})
	on, err := host.IsModuleEnabled(sysCtx, reader, tenant.SystemTenantID, "loyalty")
	if err != nil || !on {
		t.Fatalf("system tenant optional module = %v, err=%v; want true", on, err)
	}
	custCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "customer-tenant"})
	on, err = host.IsModuleEnabled(custCtx, reader, "customer-tenant", "loyalty")
	if err != nil || on {
		t.Fatalf("customer tenant optional module = %v, err=%v; want false", on, err)
	}
}

func TestIndustryStarterPluginIDsAndNormalization(t *testing.T) {
	retail := NormalizeOptionalStarterModuleCodes(IndustryStarterPluginIDs("Retail"))
	wantRetail := []string{"giftcards", "loyalty", "promotions"}
	if len(retail) != len(wantRetail) {
		t.Fatalf("retail starters = %v, want %v", retail, wantRetail)
	}
	for i := range wantRetail {
		if retail[i] != wantRetail[i] {
			t.Fatalf("retail starters[%d] = %q, want %q", i, retail[i], wantRetail[i])
		}
	}
	// Essential/provider IDs are stripped, duplicates collapsed, aliases mapped.
	normalized := NormalizeOptionalStarterModuleCodes([]string{"pos", "auth", "knowledge", "loyalty", "LOYALTY"})
	wantNorm := []string{"knowledge_management", "loyalty"}
	if len(normalized) != len(wantNorm) || normalized[0] != wantNorm[0] || normalized[1] != wantNorm[1] {
		t.Fatalf("normalized = %v, want %v", normalized, wantNorm)
	}
}
