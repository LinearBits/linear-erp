package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// taxRule is a tax.determine_rate rule: a rate by tax category, and what it
// was asked.
type taxRule struct {
	own   bool
	texts []string
	rates map[string]float64
	zero  map[string]bool
	fail  map[string]bool
	asked []map[string]any
}

func (r *taxRule) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	r.asked = append(r.asked, input)
	category := input["product_category"].(string)
	if r.fail[category] {
		return nil, errors.New("the rule cannot run")
	}
	out := map[string]any{"apply_zero_tax": r.zero[category], "taxable_shipping": true, "rate_override_pct": -1.0, "reason": ""}
	if rate, ok := r.rates[category]; ok {
		out["rate_override_pct"] = rate
	}
	source := "platform"
	if r.own {
		source = "company"
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": source, "revision": 3}}, nil
}
func (*taxRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*taxRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (r *taxRule) Own(context.Context, string) (bool, error)       { return r.own, nil }
func (r *taxRule) OwnTexts(context.Context, string) ([]string, error) {
	return r.texts, nil
}

func (r *taxRule) publish(t *testing.T) {
	t.Helper()
	runner.Register(r)
	t.Cleanup(func() { runner.Register(nil) })
}

// egypt is a company that charges 14% and, on food, 5% more.
func egypt(t *testing.T, products ...map[string]any) (context.Context, *DefaultService, *pastRepo) {
	t.Helper()
	zone := &types.TaxZone{CountryCode: "EG", StateCode: "GZ"}
	zone.ID = "zone-1"
	repo := &pastRepo{fakeRepo: fakeRepo{defaultZone: zone, rules: []*types.TaxRule{
		newRule("vat", "VAT", 14, 0, false, ""), newRule("food", "Food", 5, 1, false, "food"),
	}}}
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	for _, product := range products {
		product["tenant_id"], product["company_id"] = "t1", "c1"
		if _, err := port.Create(ctx, "Product", product); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}), repo).(*DefaultService)
	return ctx, svc, repo
}

type pastRepo struct {
	fakeRepo
	past []types.PastRules
}

func (r *pastRepo) GetPastRules(context.Context, string, string, time.Time, time.Time) ([]types.PastRules, error) {
	return r.past, nil
}

func taxesOf(t *testing.T, ctx context.Context, svc *DefaultService, lines ...plugincaps.LineTaxInput) []float64 {
	t.Helper()
	taxes, err := svc.LineTaxes(ctx, "t1", "c1", lines)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]float64, len(taxes))
	for i := range taxes {
		out[i] = roundRate(taxes[i].Tax)
	}
	return out
}

func TestLineTaxes_FollowTheCompanysOwnRule(t *testing.T) {
	ctx, svc, _ := egypt(t)
	lines := []plugincaps.LineTaxInput{
		{Net: 100},                       // left to the zone
		{Net: 100, TaxCategory: "food"},  // left to the zone
		{Net: 100, TaxCategory: "Books"}, // the rule: 5
		{Net: 105, TaxCategory: "books", PriceIncludesTax: true}, // the rule, inside the price
		{Net: 100, TaxCategory: "medicine"},                      // the rule: none
		{Net: 100, TaxCategory: "books", TaxRate: ratePtr(10)},   // the product's own rate
		{Net: 100, TaxCategory: plugincaps.TaxCategoryExempt},    // never taxed
		{Net: 100, TaxCategory: "luxury", Channel: "sales"},      // the rule: 14, booked on VAT
		{Net: 100, TaxCategory: "luxury", CountryCode: "SA"},     // asked apart
		{Net: 100, TaxCategory: "Books", Channel: "sales"},       // asked apart
		{Net: 100, TaxCategory: "nonsense"},                      // 140% is no rate
		{Net: 100, TaxCategory: "broken"},                        // the rule cannot run
		{Net: 100, TaxCategory: "books", CountryCode: "EG", StateCode: "GZ"},
	}
	if got := taxesOf(t, ctx, svc, lines...); !slices.Equal(got, []float64{14, 19, 14, roundRate(105 * 14 / 114.0), 14, 10, 0, 14, 14, 14, 14, 14, 14}) {
		t.Fatalf("taxes without a rule = %v", got)
	}

	rule := &taxRule{
		own: true, rates: map[string]float64{"books": 5, "luxury": 14, "nonsense": 140},
		zero: map[string]bool{"medicine": true}, fail: map[string]bool{"broken": true},
	}
	rule.publish(t)
	recorded, decisions := logicinvoke.WithDecisions(ctx)
	if got := taxesOf(t, recorded, svc, lines...); !slices.Equal(got, []float64{14, 19, 5, 5, 0, 10, 0, 14, 14, 5, 14, 14, 5}) {
		t.Fatalf("taxes under the rule = %v", got)
	}
	taxes, err := svc.LineTaxes(ctx, "t1", "c1", lines)
	if err != nil {
		t.Fatal(err)
	}
	if len(taxes[7].Rules) != 1 || taxes[7].Rules[0].RuleID != "vat" || len(taxes[2].Rules) != 0 || taxes[2].Rate != 5 {
		t.Fatalf("booked on %+v and %+v", taxes[7], taxes[2])
	}
	if list := decisions.List(); len(list) != 1 || list[0].Outcome != "5% tax, no tax, 14% tax" || list[0].Revision != 3 {
		t.Fatalf("recorded = %+v", list)
	}
	first := rule.asked[0]
	if first["country_code"] != "EG" || first["state_code"] != "GZ" || first["channel"] != "pos" || first["product_category"] != "" ||
		first["customer_tax_exempt"] != false || first["is_shipping"] != false {
		t.Fatalf("asked %v", first)
	}
	if asked := len(rule.asked) / 2; asked != 9 {
		t.Fatalf("asked %d times for 9 questions", asked)
	}
}

// The rule engine tells "Books" from "books"; the tax zone's rates never did.
func TestLineTaxes_AsksInTheRulesOwnSpelling(t *testing.T) {
	ctx, svc, _ := egypt(t)
	(&taxRule{own: true, texts: []string{"Reduced", "Printed Books"}, rates: map[string]float64{"Printed Books": 5}}).publish(t)
	if got := taxesOf(t, ctx, svc, plugincaps.LineTaxInput{Net: 100, TaxCategory: "printed books"}); got[0] != 5 {
		t.Fatalf("tax = %v, want 5", got)
	}
}

func TestLineTaxes_ThePlatformsExampleIsNotAsked(t *testing.T) {
	ctx, svc, _ := egypt(t, map[string]any{"id": "p1", "name": "Novel", "tax_category": "books"})
	rule := &taxRule{rates: map[string]float64{"": 3, "books": 5}}
	rule.publish(t)
	if got := taxesOf(t, ctx, svc, plugincaps.LineTaxInput{Net: 100}, plugincaps.LineTaxInput{Net: 100, TaxCategory: "books"}); !slices.Equal(got, []float64{14, 14}) {
		t.Fatalf("taxes = %v, want the zone's", got)
	}
	table, err := svc.TaxRates(ctx, "t1", "c1")
	if err != nil || table.DefaultRate != 14 || len(table.CategoryRates) != 1 || table.CategoryRates["food"] != 19 {
		t.Fatalf("rate table = %+v, %v", table, err)
	}
	if len(rule.asked) != 0 {
		t.Fatalf("asked %v", rule.asked)
	}
}

// A till adds up its cart from TaxRates, and the server charges LineTaxes.
func TestTaxRates_AgreeWithLineTaxesUnderTheCompanysRule(t *testing.T) {
	products := func() []map[string]any {
		return []map[string]any{
			{"id": "p1", "name": "Novel", "tax_category": "Books"},
			{"id": "p2", "name": "Aspirin", "tax_category": "medicine"},
			{"id": "p3", "name": "Bread", "tax_category": "food"},
			{"id": "p4", "name": "Stamp", "tax_category": "exempt"},
			{"id": "p5", "name": "Pen"},
			{"id": "p6", "name": "Toy", "tax_category": "toys"},
		}
	}
	for name, rule := range map[string]*taxRule{
		"by category":    {own: true, rates: map[string]float64{"books": 5}, zero: map[string]bool{"medicine": true}},
		"everything":     {own: true, rates: map[string]float64{"": 8, "books": 8, "medicine": 8, "food": 8, "toys": 8}},
		"a failing rule": {own: true, rates: map[string]float64{"books": 5}, fail: map[string]bool{"": true, "food": true}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, svc, _ := egypt(t, products()...)
			rule.publish(t)
			table, err := svc.TaxRates(ctx, "t1", "c1")
			if err != nil {
				t.Fatal(err)
			}
			if _, listed := table.CategoryRates["exempt"]; listed || !table.HasDefaultZone {
				t.Fatalf("rate table = %+v", table)
			}
			for _, category := range []string{"", "Books", "medicine", "food", "toys"} {
				till := table.DefaultRate
				if rate, ok := table.CategoryRates[category]; ok {
					till = rate
				}
				if server := taxesOf(t, ctx, svc, plugincaps.LineTaxInput{Net: 100, TaxCategory: category})[0]; server != till {
					t.Errorf("%q: the till charges %v, the server %v", category, till, server)
				}
			}
		})
	}
}

// A line the rule decides needs no tax zone.
func TestLineTaxes_RuleWithoutATaxZone(t *testing.T) {
	ctx, svc, repo := egypt(t)
	repo.defaultZone, repo.rules = nil, nil
	(&taxRule{own: true, rates: map[string]float64{"books": 5}}).publish(t)
	if got := taxesOf(t, ctx, svc, plugincaps.LineTaxInput{Net: 100, TaxCategory: "books"}); got[0] != 5 {
		t.Fatalf("tax = %v, want 5", got)
	}
	if _, err := svc.LineTaxes(ctx, "t1", "c1", []plugincaps.LineTaxInput{{Net: 100}}); err == nil {
		t.Fatal("a line the rule leaves to a zone that does not exist was taxed")
	}
	table, err := svc.TaxRates(ctx, "t1", "c1")
	if err != nil || table.HasDefaultZone || table.DefaultRate != 0 {
		t.Fatalf("rate table = %+v, %v", table, err)
	}
}

// A till that was offline while the rule was published took the zone's tax.
func TestPastLineTaxes_BeforeTheRuleWasPublished(t *testing.T) {
	ctx, svc, repo := egypt(t)
	until := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	repo.past = []types.PastRules{{Until: until, Rules: []*types.TaxRule{newRule("old", "Old VAT", 10, 0, false, "")}}}
	lines := []plugincaps.LineTaxInput{{Net: 100}, {Net: 100, TaxCategory: "books"}}
	taxed := func() [][2]float64 {
		t.Helper()
		past, err := svc.PastLineTaxes(ctx, "t1", "c1", lines, until.AddDate(0, 0, -7), until)
		if err != nil {
			t.Fatal(err)
		}
		out := make([][2]float64, len(past))
		for i, p := range past {
			out[i] = [2]float64{roundRate(p.Lines[0].Tax), roundRate(p.Lines[1].Tax)}
		}
		return out
	}
	if got := taxed(); !slices.Equal(got, [][2]float64{{10, 10}}) {
		t.Fatalf("without a rule = %v", got)
	}
	(&taxRule{own: true, rates: map[string]float64{"books": 5}}).publish(t)
	got := taxed()
	for _, want := range [][2]float64{{14, 14}, {10, 10}, {10, 5}} {
		if !slices.Contains(got, want) {
			t.Errorf("under the rule = %v, want %v among them", got, want)
		}
	}
}

func TestLineTaxes_DeliveryCharge(t *testing.T) {
	ctx, svc, _ := egypt(t)
	rule := &shippingRule{taxRule: taxRule{own: true}}
	rule.publish(t)
	charge := func(stated *float64) float64 {
		t.Helper()
		return taxesOf(t, ctx, svc, plugincaps.LineTaxInput{Net: 100, Shipping: true, TaxRate: stated})[0]
	}
	rule.taxable, rule.rate = true, -1
	if zone, stated := charge(nil), charge(ratePtr(9)); zone != 14 || stated != 9 {
		t.Fatalf("a rule that sets no rate: %v and %v, want the zone's 14 and the document's 9", zone, stated)
	}
	rule.rate = 3
	if got := charge(ratePtr(9)); got != 3 {
		t.Fatalf("a rule that sets 3%%: %v", got)
	}
	rule.taxable = false
	if got := charge(ratePtr(9)); got != 0 {
		t.Fatalf("a rule that leaves delivery untaxed: %v", got)
	}
}

type shippingRule struct {
	taxRule
	taxable bool
	rate    float64
}

func (r *shippingRule) publish(t *testing.T) {
	t.Helper()
	runner.Register(r)
	t.Cleanup(func() { runner.Register(nil) })
}

func (r *shippingRule) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	if input["is_shipping"] != true {
		return nil, errors.New("asked about goods")
	}
	return &runner.Result{Output: map[string]any{
		"apply_zero_tax": false, "taxable_shipping": r.taxable, "rate_override_pct": r.rate,
	}, Trace: map[string]any{"source": "company"}}, nil
}
