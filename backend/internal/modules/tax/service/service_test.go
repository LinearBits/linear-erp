package service

import (
	"context"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// fakeRepo is a minimal in-test Repository that returns a fixed default zone and
// a fixed set of rules.
type fakeRepo struct {
	defaultZone *types.TaxZone
	rules       []*types.TaxRule
	zonesByID   map[string]*types.TaxZone

	lastGetZoneTenant  string
	lastGetZoneCompany string
	lastGetZoneID      string
	evictions          []string
}

func (f *fakeRepo) EvictTenantCache(_ context.Context, tenantID string) {
	f.evictions = append(f.evictions, tenantID)
}

func TestTaxCacheEvictionWaitsForCommit(t *testing.T) {
	repo := &fakeRepo{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})
	txCtx, hooks := db.ContextWithCommitHooks(ctx)
	evictTaxCache(txCtx, repo)
	if len(repo.evictions) != 0 {
		t.Fatal("cache was evicted before commit")
	}
	hooks.Run()
	if len(repo.evictions) != 1 || repo.evictions[0] != "tenant-1" {
		t.Fatalf("committed cache eviction = %v", repo.evictions)
	}
}

// Archiving or restoring a rule evicts the cached rules (AfterLifecycle): an
// archived rule would otherwise keep taxing sales until the cache expires.
func TestTaxRuleArchiveAndRestoreEvictTheCache(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := &fakeRepo{}
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}), repo).(*DefaultService)
	scope := tenant.FromContext(ctx)
	if _, err := port.Create(ctx, "TaxRule", map[string]any{
		"id": "rule-1", "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "name": "VAT", "rate": 14.0, "is_active": true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rules().Archive(ctx, "rule-1"); err != nil {
		t.Fatal(err)
	}
	if len(repo.evictions) != 1 || repo.evictions[0] != scope.TenantID {
		t.Fatalf("evictions after archive = %v", repo.evictions)
	}
	if _, err := svc.Rules().Restore(ctx, "rule-1"); err != nil {
		t.Fatal(err)
	}
	if len(repo.evictions) != 2 {
		t.Fatalf("evictions after restore = %v", repo.evictions)
	}
}

func (f *fakeRepo) GetDefaultZone(ctx context.Context, tenantID, companyID string) (*types.TaxZone, error) {
	return f.defaultZone, nil
}

func (f *fakeRepo) GetRulesByZone(ctx context.Context, tenantID, companyID, zoneID string) ([]*types.TaxRule, error) {
	return f.rules, nil
}

func (f *fakeRepo) GetPastRules(context.Context, string, string, time.Time, time.Time) ([]types.PastRules, error) {
	return nil, nil
}

func (f *fakeRepo) GetZoneByID(ctx context.Context, tenantID, companyID, id string) (*types.TaxZone, error) {
	f.lastGetZoneTenant = tenantID
	f.lastGetZoneCompany = companyID
	f.lastGetZoneID = id
	z := f.zonesByID[id]
	if z == nil || z.TenantID != tenantID {
		return nil, nil
	}
	if z.CompanyID != "" && z.CompanyID != companyID {
		return nil, nil
	}
	return z, nil
}

// newRule builds a TaxRule with the embedded BaseModel.ID populated so the
// per-rule tax line aggregation in CalculateTax has a stable key.
func newRule(id, name string, rate float64, priority int, isCompound bool, category string) *types.TaxRule {
	r := &types.TaxRule{
		Name:            name,
		Rate:            rate,
		Priority:        priority,
		IsCompound:      isCompound,
		ProductCategory: category,
		IsActive:        true,
	}
	r.ID = id
	return r
}

// almostEqual compares two monetary amounts allowing for float representation
// noise well below a cent.
func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

func ratePtr(v float64) *float64 { return &v }

func TestSetUpDefaultZoneAcceptsZeroRate(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := &fakeRepo{}
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}), repo).(*DefaultService)
	if err := svc.SetUpDefaultZone(ctx, "tenant-test", "company-test", DefaultZoneFor(0, "", nil)); err != nil {
		t.Fatal(err)
	}
	zones, _, err := port.List(ctx, "TaxZone", map[string]any{"company_id": "company-test", "is_default": true}, 10, 0)
	if err != nil || len(zones) != 1 {
		t.Fatalf("zero-rate default zone = %v, err=%v", zones, err)
	}
	rules, _, err := port.List(ctx, "TaxRule", nil, 10, 0)
	if err != nil || len(rules) != 0 {
		t.Fatalf("zero-rate setup created rules %v, err=%v", rules, err)
	}
	repo.defaultZone = &types.TaxZone{}
	repo.defaultZone.ID = zones[0]["id"].(string)
	lines, err := svc.LineTaxes(ctx, "tenant-test", "company-test", []plugincaps.LineTaxInput{{Net: 100}})
	if err != nil || len(lines) != 1 || lines[0].Tax != 0 {
		t.Fatalf("zero-rate line tax = %v, err=%v", lines, err)
	}
	table, err := svc.TaxRates(ctx, "tenant-test", "company-test")
	if err != nil || !table.HasDefaultZone || table.DefaultRate != 0 {
		t.Fatalf("zero-rate table = %+v, err=%v", table, err)
	}
}

func TestSetUpDefaultZoneRejectsInvalidRateBeforeCreatingZone(t *testing.T) {
	for _, rate := range []float64{-1, 101, math.NaN(), math.Inf(1)} {
		ctx := testutil.AdminContext(t)
		port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
		svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}), &fakeRepo{}).(*DefaultService)
		if err := svc.SetUpDefaultZone(ctx, "tenant-test", "company-test", DefaultZoneFor(rate, "", nil)); err == nil {
			t.Fatalf("invalid rate %v was accepted", rate)
		}
		zones, _, err := port.List(ctx, "TaxZone", nil, 10, 0)
		if err != nil || len(zones) != 0 {
			t.Fatalf("invalid rate %v created zones %v, err=%v", rate, zones, err)
		}
	}
}

func TestDefaultZoneFor(t *testing.T) {
	egypt := func(rules ...types.DefaultZoneRule) types.DefaultZone {
		return types.DefaultZone{Name: "Egypt", Description: "Egyptian VAT", CountryCode: "EG", Rules: rules}
	}
	eg := localepack.Egypt()
	for _, tc := range []struct {
		rate    float64
		taxName string
		locale  *localepack.Locale
		want    types.DefaultZone
	}{
		{14, "VAT", eg, egypt(types.DefaultZoneRule{Name: "VAT", Code: "VAT", Rate: 14})},
		{14, "", eg, egypt(types.DefaultZoneRule{Name: "VAT", Code: "VAT", Rate: 14})},
		{0, "VAT", eg, egypt()},
		{10, "VAT", eg, egypt(types.DefaultZoneRule{Name: "VAT", Code: "VAT", Rate: 10})},
		{5, "VAT", nil, types.DefaultZone{Name: "Standard", Rules: []types.DefaultZoneRule{{Name: "VAT", Code: "VAT", Rate: 5}}}},
		{8, "", nil, types.DefaultZone{Name: "Standard", Rules: []types.DefaultZoneRule{{Name: "Sales tax", Code: "SALES", Rate: 8}}}},
		{0, "", nil, types.DefaultZone{Name: "Standard"}},
	} {
		if got := DefaultZoneFor(tc.rate, tc.taxName, tc.locale); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("DefaultZoneFor(%v, %q, %v) = %+v, want %+v", tc.rate, tc.taxName, tc.locale != nil, got, tc.want)
		}
	}
}

// storedZones resolves the zones the CRUD port holds, as the repository does.
type storedZones struct {
	*fakeRepo
	port plugincaps.CRUDPort
}

func (r storedZones) GetZoneByID(ctx context.Context, _, _, id string) (*types.TaxZone, error) {
	row, err := r.port.Get(ctx, "TaxZone", id)
	if err != nil || row == nil {
		return nil, err
	}
	zone := &types.TaxZone{}
	zone.ID = id
	return zone, nil
}

// An Egyptian company's default zone is the Egypt pack's, with its VAT rule.
func TestSetUpDefaultZoneForAnEgyptianCompany(t *testing.T) {
	ctx := testutil.AdminContext(t)
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}), storedZones{&fakeRepo{}, port}).(*DefaultService)
	if err := svc.SetUpDefaultZone(ctx, "tenant-test", "company-test", DefaultZoneFor(14, "VAT", localepack.Egypt())); err != nil {
		t.Fatal(err)
	}
	zones, _, err := port.List(ctx, "TaxZone", map[string]any{"company_id": "company-test", "is_default": true}, 10, 0)
	if err != nil || len(zones) != 1 || zones[0]["name"] != "Egypt" || zones[0]["country_code"] != "EG" || zones[0]["description"] != "Egyptian VAT" {
		t.Fatalf("default zone = %v, err=%v", zones, err)
	}
	rules, _, err := port.List(ctx, "TaxRule", nil, 10, 0)
	if err != nil || len(rules) != 1 || rules[0]["code"] != "VAT" || rules[0]["rate"] != 14.0 || rules[0]["tax_zone_id"] != zones[0]["id"] {
		t.Fatalf("rules = %v, err=%v", rules, err)
	}
}

// A default zone that a failed attempt left with some of its rules gets the
// rest on redelivery; the rules it has stay as they are.
func TestSetUpDefaultZoneAddsTheMissingRules(t *testing.T) {
	ctx := testutil.AdminContext(t)
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	zone := &types.TaxZone{}
	zone.ID, zone.TenantID, zone.CompanyID = "zone-1", "tenant-test", "company-test"
	vat := newRule("vat", "VAT", 14, 0, false, "")
	vat.Code = "VAT"
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}),
		&fakeRepo{defaultZone: zone, rules: []*types.TaxRule{vat}, zonesByID: map[string]*types.TaxZone{"zone-1": zone}}).(*DefaultService)
	spec := types.DefaultZone{Name: "Egypt", Rules: []types.DefaultZoneRule{
		{Name: "VAT", Code: "VAT", Rate: 14},
		{Name: "Table tax", Code: "TABLE", Rate: 5},
	}}
	if err := svc.SetUpDefaultZone(ctx, "tenant-test", "company-test", spec); err != nil {
		t.Fatal(err)
	}
	rules, _, err := port.List(ctx, "TaxRule", nil, 10, 0)
	if err != nil || len(rules) != 1 || rules[0]["code"] != "TABLE" || rules[0]["tax_zone_id"] != "zone-1" {
		t.Fatalf("rules created = %v, %v; want only the missing TABLE rule", rules, err)
	}
	zones, _, err := port.List(ctx, "TaxZone", nil, 10, 0)
	if err != nil || len(zones) != 0 {
		t.Fatalf("zones created = %v, %v; the company's zone stays", zones, err)
	}
}

func TestLineTaxes(t *testing.T) {
	zone := &types.TaxZone{}
	zone.ID = "zone-1"
	rules := []*types.TaxRule{
		newRule("vat", "VAT", 14, 0, false, ""),
		newRule("levy", "Levy", 10, 1, true, "tobacco"),
		newRule("food", "Food", 5, 2, false, "food"),
	}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), &fakeRepo{defaultZone: zone, rules: rules}).(*DefaultService)
	lines := []plugincaps.LineTaxInput{
		{Net: 100},                                              // general: 14
		{Net: 100, TaxCategory: "tobacco"},                      // 14 + 10% of 114 = 25.4
		{Net: 100, TaxCategory: "food"},                         // 14 + 5 = 19
		{Net: 100, TaxCategory: "exempt"},                       // 0
		{Net: 100, TaxRate: ratePtr(0)},                         // zero-rated: 0
		{Net: 100, TaxRate: ratePtr(14)},                        // own rate, booked on VAT
		{Net: 100, TaxRate: ratePtr(7)},                         // own rate, no rule has it
		{Net: 100, TaxRate: ratePtr(5), TaxCategory: "food"},    // own rate, booked on Food
		{Net: 100, TaxRate: ratePtr(5), TaxCategory: "tobacco"}, // Food rule does not apply
		{Net: -5}, // nothing below zero
	}
	got, err := svc.LineTaxes(context.Background(), "t1", "c1", lines)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		tax   float64
		rules map[string]float64
	}{
		{14, map[string]float64{"vat": 14}},
		{25.4, map[string]float64{"vat": 14, "levy": 11.4}},
		{19, map[string]float64{"vat": 14, "food": 5}},
		{0, nil},
		{0, nil},
		{14, map[string]float64{"vat": 14}},
		{7, nil},
		{5, map[string]float64{"food": 5}},
		{5, nil},
		{0, map[string]float64{"vat": 0}},
	}
	for i, w := range want {
		if !almostEqual(got[i].Tax, w.tax) || !almostEqual(got[i].Rate, w.tax) && lines[i].Net == 100 {
			t.Errorf("line %d: tax %v rate %v, want %v", i, got[i].Tax, got[i].Rate, w.tax)
		}
		for _, r := range got[i].Rules {
			if !almostEqual(r.Tax, w.rules[r.RuleID]) {
				t.Errorf("line %d rule %s: %v, want %v", i, r.RuleID, r.Tax, w.rules[r.RuleID])
			}
		}
		if len(got[i].Rules) != len(w.rules) {
			t.Errorf("line %d: rules %+v, want %v", i, got[i].Rules, w.rules)
		}
	}
	table, err := svc.TaxRates(context.Background(), "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	if !table.HasDefaultZone || table.DefaultRate != 14 || table.CategoryRates["tobacco"] != 25.4 || table.CategoryRates["food"] != 19 {
		t.Fatalf("rate table = %+v", table)
	}
}

func TestLineTaxes_PriceIncludesTaxBacksTaxOut(t *testing.T) {
	zone := &types.TaxZone{}
	zone.ID = "zone-1"
	rules := []*types.TaxRule{
		newRule("vat", "VAT", 14, 0, false, ""),
		newRule("levy", "Levy", 10, 1, true, "tobacco"),
	}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), &fakeRepo{defaultZone: zone, rules: rules}).(*DefaultService)
	got, err := svc.LineTaxes(context.Background(), "t1", "c1", []plugincaps.LineTaxInput{
		{Net: 114, PriceIncludesTax: true},                           // 100 + 14
		{Net: 125.4, PriceIncludesTax: true, TaxCategory: "tobacco"}, // 100 + 14 + 11.4
		{Net: 107, PriceIncludesTax: true, TaxRate: ratePtr(7)},      // own rate wins over zone VAT
	})
	if err != nil {
		t.Fatal(err)
	}
	if !almostEqual(got[0].Tax, 14) || !almostEqual(got[0].Rate, 14) {
		t.Errorf("general line = %+v", got[0])
	}
	if !almostEqual(got[1].Tax, 25.4) || !almostEqual(got[1].Rules[0].Tax, 14) || !almostEqual(got[1].Rules[1].Tax, 11.4) {
		t.Errorf("compound line = %+v", got[1])
	}
	if !almostEqual(got[2].Tax, 7) || len(got[2].Rules) != 0 {
		t.Errorf("own-rate line under zone rules = %+v", got[2])
	}
}

func TestLineTaxes_NoDefaultZoneTaxesOnlyOwnRates(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), &fakeRepo{}).(*DefaultService)
	got, err := svc.LineTaxes(context.Background(), "t1", "c1", []plugincaps.LineTaxInput{{Net: 50, TaxRate: ratePtr(10)}})
	if err != nil {
		t.Fatal(err)
	}
	if !almostEqual(got[0].Tax, 5) || len(got[0].Rules) != 0 {
		t.Fatalf("lines = %+v", got)
	}
	table, err := svc.TaxRates(context.Background(), "t1", "c1")
	if err != nil || table.HasDefaultZone || table.DefaultRate != 0 {
		t.Fatalf("rate table = %+v (%v), want no default zone", table, err)
	}
}

func TestLineTaxes_NoDefaultZoneErrorsWithoutOwnRate(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), &fakeRepo{}).(*DefaultService)
	_, err := svc.LineTaxes(context.Background(), "t1", "c1", []plugincaps.LineTaxInput{{Net: 50}})
	if err == nil {
		t.Fatal("untaxed line with no default zone must error")
	}
}

func TestLineTaxesRejectsInvalidNumbers(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), &fakeRepo{}).(*DefaultService)
	for _, line := range []plugincaps.LineTaxInput{
		{Net: math.NaN(), TaxRate: ratePtr(10)},
		{Net: math.Inf(1), TaxRate: ratePtr(10)},
		{Net: 100, TaxRate: ratePtr(math.NaN())},
		{Net: 100, TaxRate: ratePtr(math.Inf(1))},
		{Net: 100, TaxRate: ratePtr(-1)},
		{Net: 100, TaxRate: ratePtr(101)},
	} {
		if _, err := svc.LineTaxes(context.Background(), "t1", "c1", []plugincaps.LineTaxInput{line}); err == nil {
			t.Errorf("accepted invalid tax input %+v", line)
		}
	}
}

func TestTaxRatesRejectsInvalidStoredRule(t *testing.T) {
	zone := &types.TaxZone{}
	zone.ID = "zone-1"
	for _, rate := range []float64{math.NaN(), math.Inf(1), -1, 101} {
		svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), &fakeRepo{
			defaultZone: zone, rules: []*types.TaxRule{newRule("bad", "Bad", rate, 0, false, "")},
		}).(*DefaultService)
		if _, err := svc.TaxRates(context.Background(), "t1", "c1"); err == nil {
			t.Errorf("accepted stored tax rule rate %v", rate)
		}
	}
}

func TestLineTaxesLargeInclusiveAmountDoesNotOverflow(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), &fakeRepo{}).(*DefaultService)
	net := math.MaxFloat64 / 2
	got, err := svc.LineTaxes(context.Background(), "t1", "c1", []plugincaps.LineTaxInput{
		{Net: net, PriceIncludesTax: true, TaxRate: ratePtr(100)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || math.IsInf(got[0].Tax, 0) || math.IsNaN(got[0].Tax) || got[0].Tax != net/2 {
		t.Fatalf("inclusive tax = %+v, want %v", got, net/2)
	}
}

func TestPersistTaxEntriesForOrder_AggregatesPerRuleAndIsIdempotent(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	reg := pluginkit.NewServiceRegistry()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg}), &fakeRepo{}).(*DefaultService)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	lines := []map[string]any{
		{"tax_rule_id": "r1", "tax_amount": 1.5, "tax_rate": 10.0},
		{"tax_rule_id": "r1", "tax_amount": 2.5, "tax_rate": 10.0},
		{"tax_rule_id": "r2", "tax_amount": 0.7, "tax_rate": 7.0},
	}
	for i := 0; i < 2; i++ {
		if err := svc.PersistTaxEntriesForOrder(ctx, "sale", "s-1", lines); err != nil {
			t.Fatalf("persist #%d: %v", i, err)
		}
	}
	rows, _, err := crud.NewCRUDPort(mock).List(ctx, string(types.EntityTaxEntry), map[string]any{"entity_id": "s-1"}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("want one entry per rule after a retry, got %d: %v", len(rows), rows)
	}
	for _, r := range rows {
		if r["tax_rule_id"] == "r1" && !almostEqual(r["amount"].(float64), 4.0) {
			t.Fatalf("r1 amount = %v, want 4", r["amount"])
		}
	}
}

func TestMakingAZoneDefaultReleasesTheOldDefault(t *testing.T) {
	ctx := testutil.AdminContext(t)
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}), &fakeRepo{}).(*DefaultService)
	scope := map[string]any{"tenant_id": "tenant-test", "company_id": "company-test"}
	with := func(extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range scope {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	first, err := svc.Create(ctx, with(map[string]any{"name": "Standard", "is_default": true}))
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Create(ctx, with(map[string]any{"name": "Giza"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, second["id"].(string), map[string]any{"is_default": true}); err != nil {
		t.Fatalf("make Giza default: %v", err)
	}
	defaults, _, err := port.List(ctx, "TaxZone", with(map[string]any{"is_default": true}), 10, 0)
	if err != nil || len(defaults) != 1 || defaults[0]["id"] != second["id"] {
		t.Fatalf("default zones = %v (err %v), want only Giza", defaults, err)
	}
	if _, err := svc.Create(ctx, with(map[string]any{"name": "Alex", "is_default": true})); err != nil {
		t.Fatalf("create a new default zone: %v", err)
	}
	old, _ := port.Get(ctx, "TaxZone", first["id"].(string))
	giza, _ := port.Get(ctx, "TaxZone", second["id"].(string))
	if old["is_default"] == true || giza["is_default"] == true {
		t.Fatalf("old defaults kept is_default: %v %v", old["is_default"], giza["is_default"])
	}
}
