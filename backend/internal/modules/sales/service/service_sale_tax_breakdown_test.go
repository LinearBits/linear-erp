package service

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func unmarshalBreakdown(t *testing.T, raw json.RawMessage) []plugincaps.TaxBreakdownItem {
	t.Helper()
	var items []plugincaps.TaxBreakdownItem
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatalf("unmarshal breakdown: %v", err)
	}
	return items
}

// The breakdown is the booked line tax per rule, and per rate for tax no
// rule levied, named after the rule (a rule without a name by its rate).
func TestBuildSaleTaxBreakdown(t *testing.T) {
	items := []types.ProcessSaleItem{
		{TaxRate: 19, TaxTotal: decimal.NewFromFloat(19), Taxes: []types.SaleLineTax{{RuleID: "vat", Name: "VAT", Rate: 14, Amount: 14}, {RuleID: "lux", Rate: 5, Amount: 5}}},
		{TaxRate: 14, TaxTotal: decimal.NewFromFloat(7), Taxes: []types.SaleLineTax{{RuleID: "vat", Name: "VAT", Rate: 14, Amount: 7}}},
		{TaxRate: 8.25, TaxTotal: decimal.NewFromFloat(8.25)},
		{TaxRate: 0, TaxTotal: decimal.Zero},
	}
	got := unmarshalBreakdown(t, buildSaleTaxBreakdown(items, 2))
	want := []plugincaps.TaxBreakdownItem{
		{TaxID: "vat", TaxName: "VAT", Rate: 14, Amount: 21},
		{TaxID: "lux", TaxName: "Tax 5%", Rate: 5, Amount: 5},
		{TaxName: "Tax 8.25%", Rate: 8.25, Amount: 8.25},
	}
	if len(got) != len(want) {
		t.Fatalf("breakdown = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("breakdown = %+v, want %+v", got, want)
		}
	}
	if raw := buildSaleTaxBreakdown([]types.ProcessSaleItem{{TaxTotal: decimal.Zero}}, 2); raw != nil {
		t.Fatalf("untaxed sale breakdown = %s, want nil", raw)
	}
}
