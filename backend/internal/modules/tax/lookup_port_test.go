package tax

import (
	"context"
	"math"
	"testing"

	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fakeTaxService struct {
	types.Service
	tenantID, companyID string
}

func (f *fakeTaxService) LineTaxes(_ context.Context, tenantID, companyID string, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	f.tenantID, f.companyID = tenantID, companyID
	return make([]plugincaps.LineTax, len(lines)), nil
}

type taxableFakeTaxService struct{ types.Service }

func (taxableFakeTaxService) LineTaxes(_ context.Context, _, _ string, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	out := make([]plugincaps.LineTax, len(lines))
	for i, line := range lines {
		if line.TaxCategory != plugincaps.TaxCategoryExempt {
			out[i] = plugincaps.LineTax{Tax: line.Net * 0.1, Rate: 10}
		}
	}
	return out, nil
}

// The port taxes in the caller's company.
func TestTaxCalculationPort(t *testing.T) {
	svc := &fakeTaxService{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := NewTaxCalculationPort(svc, nil).LineTaxes(ctx, []plugincaps.LineTaxInput{{Net: 1}}); err != nil || svc.tenantID != "t1" || svc.companyID != "c1" {
		t.Fatalf("LineTaxes = %v, scope %s/%s", err, svc.tenantID, svc.companyID)
	}
}

func TestFinalizeDocumentTaxOutput_InclusiveShipping(t *testing.T) {
	out, err := finalizeDocumentTaxOutput(map[string]any{
		"subtotal": 0.0, "line_tax_total": 0.0, "shipping_amount": 110.0,
		"shipping_tax_rate": 10.0, "shipping_taxable": true, "prices_include_tax": true,
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if conv.ToFloat64(out["shipping_tax"]) != 10 || conv.ToFloat64(out["grand_total"]) != 110 {
		t.Fatalf("inclusive shipping = %+v, want shipping_tax 10 grand 110", out)
	}
}

func TestEvaluateDocumentLinesRejectsInvalidAmounts(t *testing.T) {
	port := NewTaxCalculationPort(&fakeTaxService{}, nil)
	for _, tc := range []struct {
		name  string
		input map[string]any
	}{
		{"invalid item", map[string]any{"items": []any{map[string]any{"amount": "unknown"}}}},
		{"nonfinite item", map[string]any{"items": []any{map[string]any{"amount": math.NaN()}}}},
		{"negative item", map[string]any{"items": []any{map[string]any{"amount": -1.0}}}},
		{"negative item below one minor unit", map[string]any{"items": []any{map[string]any{"amount": -0.001}}}},
		{"oversized item", map[string]any{"items": []any{map[string]any{"amount": math.MaxFloat64}}}},
		{"invalid item shape", map[string]any{"items": []any{"not an item"}}},
		{"invalid items list", map[string]any{"items": "not a list"}},
		{"invalid shipping", map[string]any{"shipping_amount": "unknown"}},
		{"negative shipping", map[string]any{"shipping_amount": -1.0}},
		{"oversized shipping", map[string]any{"shipping_amount": math.MaxFloat64}},
		{"invalid shipping rate", map[string]any{"shipping_tax_rate": "unknown"}},
		{"oversized subtotal", map[string]any{"items": []any{
			map[string]any{"amount": 4e16}, map[string]any{"amount": 4e16}, map[string]any{"amount": 4e16},
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.input["currency"] = "USD"
			if _, err := port.EvaluateDocumentLines(context.Background(), tc.input); err == nil {
				t.Fatal("invalid document was accepted")
			}
		})
	}
}

func TestEvaluateDocumentLinesAcceptsTypedItems(t *testing.T) {
	port := NewTaxCalculationPort(&fakeTaxService{}, nil)
	out, err := port.EvaluateDocumentLines(context.Background(), map[string]any{
		"currency": "USD", "items": []map[string]any{{"amount": "12.50"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines, ok := out["lines"].([]map[string]any)
	if !ok || len(lines) != 1 || conv.ToFloat64(lines[0]["amount"]) != 12.5 {
		t.Fatalf("typed items = %+v", out["lines"])
	}
}

func TestFinalizeDocumentTaxRejectsTotalOverflow(t *testing.T) {
	port := NewTaxCalculationPort(&fakeTaxService{}, nil)
	_, err := port.FinalizeDocumentTax(context.Background(), map[string]any{
		"currency": "USD",
		"items": []any{
			map[string]any{"amount": 4e16},
			map[string]any{"amount": 4e16},
		},
		"shipping_amount": 4e16,
	})
	if err == nil {
		t.Fatal("document total beyond the supported minor-unit range was accepted")
	}
}

func TestFinalizeDocumentTaxShippingOnly(t *testing.T) {
	port := NewTaxCalculationPort(&fakeTaxService{}, nil)
	out, err := port.FinalizeDocumentTax(context.Background(), map[string]any{
		"currency": "USD", "shipping_amount": 110.0, "shipping_tax_rate": 10.0,
		"shipping_taxable": true, "prices_include_tax": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if conv.ToFloat64(out["shipping_tax"]) != 10 || conv.ToFloat64(out["grand_total"]) != 110 {
		t.Fatalf("shipping-only document = %+v", out)
	}
}

func TestFinalizeDocumentTaxZeroOverrideClearsLineAndShippingTax(t *testing.T) {
	port := NewTaxCalculationPort(taxableFakeTaxService{}, nil)
	input := map[string]any{
		"currency": "USD", "items": []any{map[string]any{"amount": 100.0}},
		"shipping_amount": 10.0, "shipping_tax_rate": 10.0, "shipping_taxable": true,
	}
	taxed, err := port.FinalizeDocumentTax(context.Background(), input)
	if err != nil || conv.ToFloat64(taxed["tax_total"]) != 11 {
		t.Fatalf("taxed document = %+v, err %v", taxed, err)
	}
	input["apply_zero_tax"] = true
	zero, err := port.FinalizeDocumentTax(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	lines := zero["lines"].([]map[string]any)
	if conv.ToFloat64(zero["tax_total"]) != 0 || conv.ToFloat64(zero["grand_total"]) != 110 ||
		len(lines) != 1 || conv.ToFloat64(lines[0]["tax_amount"]) != 0 || len(lines[0]["taxes"].([]map[string]any)) != 0 {
		t.Fatalf("zero-tax document = %+v", zero)
	}
}

type capturingPersistTaxService struct {
	taxableFakeTaxService
	persisted []map[string]any
}

func (c *capturingPersistTaxService) PersistTaxEntriesForOrder(_ context.Context, _, _ string, lines []map[string]any) error {
	c.persisted = append(c.persisted, lines...)
	return nil
}

func TestFinalizeDocumentTax_PersistsShippingTaxOnlyWithRuleID(t *testing.T) {
	withRule := &capturingPersistTaxService{}
	port := NewTaxCalculationPort(withRule, nil)
	_, err := port.FinalizeDocumentTax(context.Background(), map[string]any{
		"entity_type": "sales_order", "entity_id": "so-1", "currency": "USD",
		"shipping_amount": 20.0, "shipping_tax_rate": 10.0, "shipping_taxable": true,
		"shipping_tax_rule_id": "rule-ship-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(withRule.persisted) != 1 || withRule.persisted[0]["tax_rule_id"] != "rule-ship-1" || withRule.persisted[0]["tax_amount"] != 2.0 {
		t.Fatalf("persisted = %+v, want shipping tax rule entry of 2.0", withRule.persisted)
	}

	withoutRule := &capturingPersistTaxService{}
	port2 := NewTaxCalculationPort(withoutRule, nil)
	if _, err := port2.FinalizeDocumentTax(context.Background(), map[string]any{
		"entity_type": "sales_order", "entity_id": "so-2", "currency": "USD",
		"shipping_amount": 20.0, "shipping_tax_rate": 10.0, "shipping_taxable": true,
	}); err != nil {
		t.Fatal(err)
	}
	if len(withoutRule.persisted) != 0 {
		t.Fatalf("persisted without rule id = %+v, want empty", withoutRule.persisted)
	}
}

// documentRule is a company's own tax.determine_rate rule: a rate by tax
// category for the goods, and what it says of delivery.
type documentRule struct {
	goods    map[string]float64
	delivery map[string]any
}

func (r documentRule) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	out := map[string]any{"apply_zero_tax": false, "taxable_shipping": true, "rate_override_pct": -1.0}
	if input["is_shipping"] == true {
		for k, v := range r.delivery {
			out[k] = v
		}
	} else if rate, ok := r.goods[input["product_category"].(string)]; ok {
		out["rate_override_pct"], out["apply_zero_tax"] = rate, rate == 0
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": "company"}}, nil
}
func (documentRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (documentRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (documentRule) Own(context.Context, string) (bool, error)         { return true, nil }

// zoneRepo is a company with one general tax rule of 10%.
type zoneRepo struct{ types.Repository }

func (zoneRepo) GetDefaultZone(context.Context, string, string) (*types.TaxZone, error) {
	return &types.TaxZone{CountryCode: "EG"}, nil
}

func (zoneRepo) GetRulesByZone(context.Context, string, string, string) ([]*types.TaxRule, error) {
	rule := &types.TaxRule{Name: "VAT", Rate: 10, IsActive: true}
	rule.ID = "vat"
	return []*types.TaxRule{rule}, nil
}

func TestFinalizeDocumentTax_FollowsTheCompanysOwnRule(t *testing.T) {
	port := NewTaxCalculationPort(taxservice.NewService(depstest.Complete(pluginkit.ServiceDeps{}), zoneRepo{}), nil)
	document := func(extra map[string]any) map[string]any {
		doc := map[string]any{
			"currency": "USD", "shipping_amount": 20.0,
			"items": []any{
				map[string]any{"amount": 100.0, "product_category": "food"},
				map[string]any{"amount": 100.0},
			},
		}
		for k, v := range extra {
			doc[k] = v
		}
		return doc
	}
	food := map[string]float64{"food": 5}
	for _, tc := range []struct {
		name            string
		rule            *documentRule
		extra           map[string]any
		lines, shipping float64
	}{
		{"no rule", nil, nil, 20, 0},
		{"goods by category, delivery at the zone's rate", &documentRule{goods: food}, nil, 15, 2},
		{"a rate for delivery goes before the document's", &documentRule{delivery: map[string]any{"rate_override_pct": 15.0}}, map[string]any{"shipping_tax_rate": 5.0}, 20, 3},
		{"the document's rate where the rule sets none", &documentRule{}, map[string]any{"shipping_tax_rate": 5.0}, 20, 1},
		{"delivery left untaxed", &documentRule{goods: food, delivery: map[string]any{"taxable_shipping": false}}, map[string]any{"shipping_taxable": true, "shipping_tax_rate": 5.0}, 15, 0},
		{"no tax on delivery leaves the goods taxed", &documentRule{delivery: map[string]any{"apply_zero_tax": true}}, map[string]any{"shipping_taxable": true, "shipping_tax_rate": 5.0}, 20, 0},
		{"a document that says its delivery is untaxed", &documentRule{}, map[string]any{"shipping_taxable": false}, 20, 0},
		{"the document's category for a line without one", &documentRule{goods: map[string]float64{"food": 5, "books": 0}}, map[string]any{"product_category": "books"}, 5, 2},
		{"an exempt customer", &documentRule{goods: food, delivery: map[string]any{"rate_override_pct": 15.0}}, map[string]any{"customer_tax_exempt": true}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.rule != nil {
				runner.Register(*tc.rule)
				t.Cleanup(func() { runner.Register(nil) })
			}
			out, err := port.FinalizeDocumentTax(context.Background(), document(tc.extra))
			if err != nil {
				t.Fatal(err)
			}
			var lines float64
			for _, line := range out["lines"].([]map[string]any) {
				lines += conv.ToFloat64(line["tax_amount"])
			}
			if conv.ToFloat64(out["line_tax_total"]) != tc.lines || lines != tc.lines || conv.ToFloat64(out["shipping_tax"]) != tc.shipping ||
				conv.ToFloat64(out["grand_total"]) != 220+tc.lines+tc.shipping {
				t.Fatalf("document = %+v, want %v on its lines and %v on delivery", out, tc.lines, tc.shipping)
			}
		})
	}
}

// exemptRule is the platform's example, which takes the tax off a document of
// the exempt category.
type exemptRule struct{ documentRule }

func (exemptRule) Own(context.Context, string) (bool, error) { return false, nil }
func (exemptRule) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	return &runner.Result{Output: map[string]any{
		"apply_zero_tax": input["product_category"] == "exempt", "taxable_shipping": true, "rate_override_pct": -1.0,
	}, Trace: map[string]any{"source": "platform"}}, nil
}

func TestFinalizeDocumentTax_ExemptDocumentShowsNoTaxOnItsLines(t *testing.T) {
	runner.Register(exemptRule{})
	t.Cleanup(func() { runner.Register(nil) })
	out, err := NewTaxCalculationPort(taxableFakeTaxService{}, nil).FinalizeDocumentTax(context.Background(), map[string]any{
		"currency": "USD", "product_category": "exempt", "items": []any{map[string]any{"amount": 100.0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	line := out["lines"].([]map[string]any)[0]
	if conv.ToFloat64(out["tax_total"]) != 0 || conv.ToFloat64(line["tax_amount"]) != 0 || len(line["taxes"].([]map[string]any)) != 0 {
		t.Fatalf("exempt document = %+v", out)
	}
}
