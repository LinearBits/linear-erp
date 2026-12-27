package docpricing

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var cents = Pricing{Decimals: 2}

// flatTaxer taxes every line's net at rate percent.
func flatTaxer(rate float64) Taxer {
	return func(_ context.Context, lines []Line, nets []float64, inclusive bool) ([]plugincaps.LineTax, error) {
		out := make([]plugincaps.LineTax, len(lines))
		for i := range lines {
			tax := nets[i] * rate / 100
			if inclusive {
				tax = nets[i] * rate / (100 + rate)
			}
			out[i] = plugincaps.LineTax{Tax: tax, Rate: rate}
		}
		return out, nil
	}
}

func TestPrice(t *testing.T) {
	lines := []Line{
		{ProductID: "p1", Quantity: 2, UnitPrice: 12.5, Discount: 5},
		{ProductID: "p2", Quantity: 1, UnitPrice: 40, Discount: 25, DiscountType: "PERCENT"},
	}
	got, err := Price(t.Context(), lines, 10, cents, flatTaxer(10))
	if err != nil {
		t.Fatal(err)
	}
	// Lines: 25-5 = 20 and 30-10 = 30; subtotal 50-10 = 40, taxed at 10%
	// on the nets after the header discount (16 and 24): 1.60 + 2.40.
	if got.Subtotal != 40 || got.Tax != 4 || got.Total != 44 {
		t.Fatalf("subtotal/tax/total = %v/%v/%v, want 40/4/44", got.Subtotal, got.Tax, got.Total)
	}
	if got.Lines[0].Subtotal != 20 || got.Lines[1].Subtotal != 30 || got.Lines[0].Tax != 1.6 || got.Lines[1].Tax != 2.4 {
		t.Fatalf("lines = %+v", got.Lines)
	}
	if got.Lines[0].DiscountType != "" || got.Lines[1].DiscountType != "percent" {
		t.Fatalf("discount types = %q/%q", got.Lines[0].DiscountType, got.Lines[1].DiscountType)
	}
}

// With tax-inclusive prices the tax is backed out: the total is what the
// lines ask, and the subtotal is that less the tax.
func TestPriceWithTaxInclusivePrices(t *testing.T) {
	lines := []Line{{ProductID: "p1", Quantity: 2, UnitPrice: 55}, {ProductID: "p2", Quantity: 1, UnitPrice: 22}}
	got, err := Price(t.Context(), lines, 11, Pricing{Decimals: 2, PricesIncludeTax: true}, flatTaxer(10))
	if err != nil {
		t.Fatal(err)
	}
	// 110 + 22 - 11 = 121 asked; 10% inside it is 11.
	if got.Total != 121 || got.Tax != 11 || got.Subtotal != 110 {
		t.Fatalf("subtotal/tax/total = %v/%v/%v, want 110/11/121", got.Subtotal, got.Tax, got.Total)
	}
	var lineSub float64
	for _, l := range got.Lines {
		lineSub += l.Subtotal
	}
	if math.Abs(lineSub-11-got.Subtotal) > 1e-9 {
		t.Fatalf("line subtotals %v less the header discount are not the subtotal %v", lineSub, got.Subtotal)
	}
}

// A yen document prices in whole yen.
func TestPriceInTheDocumentCurrency(t *testing.T) {
	got, err := Price(t.Context(), []Line{{ProductID: "p1", Quantity: 3, UnitPrice: 333.4}}, 0, Pricing{Decimals: 0}, flatTaxer(10))
	if err != nil {
		t.Fatal(err)
	}
	if got.Subtotal != 1000 || got.Tax != 100 || got.Total != 1100 {
		t.Fatalf("subtotal/tax/total = %v/%v/%v, want 1000/100/1100", got.Subtotal, got.Tax, got.Total)
	}
}

func TestPriceRejects(t *testing.T) {
	line := Line{ProductID: "p1", Quantity: 1, UnitPrice: 10}
	with := func(f func(*Line)) []Line { l := line; f(&l); return []Line{l} }
	cases := map[string]struct {
		lines    []Line
		discount float64
	}{
		"zero quantity":      {lines: with(func(l *Line) { l.Quantity = 0 })},
		"negative price":     {lines: with(func(l *Line) { l.UnitPrice = -1 })},
		"discount over line": {lines: with(func(l *Line) { l.Discount = 11 })},
		"percent over 100":   {lines: with(func(l *Line) { l.Discount, l.DiscountType = 101, "percent" })},
		"unknown discount":   {lines: with(func(l *Line) { l.Discount, l.DiscountType = 1, "bogus" })},
		"header discount":    {lines: []Line{line}, discount: 11},
		"negative header":    {lines: []Line{line}, discount: -1},
		"line overflow":      {lines: with(func(l *Line) { l.Quantity, l.UnitPrice = 2, math.MaxFloat64 })},
		"line range":         {lines: with(func(l *Line) { l.UnitPrice = 1e17 })},
		"document range": {lines: []Line{
			{Quantity: 1, UnitPrice: 5e16}, {Quantity: 1, UnitPrice: 5e16},
		}},
	}
	for name, tc := range cases {
		if _, err := Price(t.Context(), tc.lines, tc.discount, cents, flatTaxer(10)); err == nil {
			t.Errorf("%s: priced", name)
		}
	}
}

func TestPriceRejectsInvalidTaxAndTotal(t *testing.T) {
	for _, tc := range []struct {
		name      string
		price     float64
		tax       float64
		inclusive bool
	}{
		{name: "nonfinite tax", price: 10, tax: math.Inf(1)},
		{name: "negative tax", price: 10, tax: -1},
		{name: "tax range", price: 10, tax: 1e17},
		{name: "total range", price: 9e16, tax: 1e16},
		{name: "inclusive tax exceeds price", price: 10, tax: 20, inclusive: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			taxer := func(_ context.Context, _ []Line, _ []float64, _ bool) ([]plugincaps.LineTax, error) {
				return []plugincaps.LineTax{{Tax: tc.tax}}, nil
			}
			_, err := Price(t.Context(), []Line{{Quantity: 1, UnitPrice: tc.price}}, 0,
				Pricing{Decimals: 2, PricesIncludeTax: tc.inclusive}, taxer)
			if err == nil {
				t.Fatal("priced invalid tax or total")
			}
		})
	}
}

// A line's tax is split over the rules that levied it, in cents, and the
// parts sum to the line tax.
func TestRuleTaxes(t *testing.T) {
	levied := plugincaps.LineTax{Tax: 1.9, Rate: 19, Rules: []plugincaps.LineTaxRule{
		{RuleID: "vat", Rate: 14, Tax: 1.4}, {RuleID: "levy", Rate: 5, Tax: 0.5},
	}}
	got := RuleTaxes(levied, 1.91, 2)
	if len(got) != 2 || got[0].RuleID != "vat" || got[1].RuleID != "levy" || math.Abs(got[0].Amount+got[1].Amount-1.91) > 1e-9 {
		t.Fatalf("split = %+v", got)
	}
	if got := RuleTaxes(plugincaps.LineTax{Tax: 1, Rate: 10}, 1, 2); got != nil {
		t.Fatalf("a rate with no rule is not attributed, got %+v", got)
	}
}

func TestTaxSettingsFromRow(t *testing.T) {
	rate := func(v float64) *float64 { return &v }
	tests := []struct {
		name    string
		row     map[string]any
		want    TaxSettings
		wantSet bool
	}{
		{name: "no tax settings", row: map[string]any{"id": "p"}},
		{name: "null rate is unset", row: map[string]any{"tax_rate": nil}},
		{name: "own rate", row: map[string]any{"tax_rate": 5.0}, want: TaxSettings{Rate: rate(5)}, wantSet: true},
		{name: "explicit zero rate is kept", row: map[string]any{"tax_rate": 0.0}, want: TaxSettings{Rate: rate(0)}, wantSet: true},
		{name: "category", row: map[string]any{"tax_category": " exempt "}, want: TaxSettings{Category: "exempt"}, wantSet: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, set := TaxSettingsFromRow(tc.row)
			if set != tc.wantSet || got.Category != tc.want.Category || (got.Rate == nil) != (tc.want.Rate == nil) ||
				(got.Rate != nil && *got.Rate != *tc.want.Rate) {
				t.Fatalf("got %+v/%v, want %+v/%v", got, set, tc.want, tc.wantSet)
			}
		})
	}
}

func TestDistributeTax(t *testing.T) {
	cases := []struct {
		name string
		tax  float64
		exp  []plugincaps.LineTax
		want []float64
	}{
		{"by expected tax", 21, []plugincaps.LineTax{{Tax: 14}, {Tax: 7}}, []float64{14, 7}},
		{"exempt line takes none", 14, []plugincaps.LineTax{{Tax: 14}, {}}, []float64{14, 0}},
		{"rounding stays on the taxed lines", 14.99, []plugincaps.LineTax{{Tax: 10}, {Tax: 5}}, []float64{9.99, 5}},
		{"nothing taxable", 0, []plugincaps.LineTax{{}, {}}, []float64{0, 0}},
		{"a stray cent on untaxed lines goes by net", 0.01, []plugincaps.LineTax{{}, {}}, []float64{0.01, 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DistributeTax(tc.tax, tc.exp, []float64{100, 100}, 2)
			sum := 0.0
			for i := range tc.want {
				sum += got[i]
				if math.Abs(got[i]-tc.want[i]) > 1e-9 {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
			if math.Abs(sum-tc.tax) > 1e-9 {
				t.Fatalf("sum %v, want %v", sum, tc.tax)
			}
		})
	}
}

// A header discount finer than the currency (10% of 100.05 is 10.005) is
// taken at the currency's minor units, the same on the header as on the lines:
// the subtotal is the lines less the discount that was spread over them.
func TestPriceRoundsTheHeaderDiscountOnce(t *testing.T) {
	var nets float64
	recording := func(_ context.Context, lines []Line, lineNets []float64, _ bool) ([]plugincaps.LineTax, error) {
		for _, n := range lineNets {
			nets += n
		}
		return make([]plugincaps.LineTax, len(lines)), nil
	}
	lines := []Line{{ProductID: "p1", Quantity: 1, UnitPrice: 60}, {ProductID: "p2", Quantity: 1, UnitPrice: 40}}
	got, err := Price(t.Context(), lines, 10.005, cents, recording)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(nets-89.99) > 1e-9 {
		t.Fatalf("lines after the discount = %v, want 89.99", nets)
	}
	if got.Subtotal != 89.99 || got.Total != 89.99 {
		t.Fatalf("subtotal/total = %v/%v, want 89.99/89.99 (the lines after the discount)", got.Subtotal, got.Total)
	}
}

// A tax-exempt document taxes no line, with or without tax-inclusive prices:
// the customer pays what the lines ask, before tax.
func TestPriceTaxExempt(t *testing.T) {
	lines := []Line{{ProductID: "p1", Quantity: 2, UnitPrice: 55}}
	called := false
	taxer := func(ctx context.Context, l []Line, nets []float64, inclusive bool) ([]plugincaps.LineTax, error) {
		called = true
		return flatTaxer(10)(ctx, l, nets, inclusive)
	}
	for _, inclusive := range []bool{false, true} {
		got, err := Price(t.Context(), lines, 0, Pricing{Decimals: 2, PricesIncludeTax: inclusive, TaxExempt: true}, taxer)
		if err != nil {
			t.Fatal(err)
		}
		if got.Subtotal != 110 || got.Tax != 0 || got.Total != 110 || got.Lines[0].Tax != 0 || got.Lines[0].Subtotal != 110 {
			t.Fatalf("inclusive=%v: subtotal/tax/total = %v/%v/%v, lines %+v; want 110/0/110", inclusive, got.Subtotal, got.Tax, got.Total, got.Lines)
		}
	}
	if called {
		t.Fatal("a tax-exempt document asked the tax engine")
	}
}

type channelTax struct {
	plugincaps.TaxCalculationPort
	asked []string
}

func (c *channelTax) LineTaxes(_ context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	for _, l := range lines {
		c.asked = append(c.asked, l.Channel)
	}
	return make([]plugincaps.LineTax, len(lines)), nil
}

// The company's own tax rule is told where a line is sold or bought.
func TestCatalogTaxer_NamesTheChannel(t *testing.T) {
	lines := []Line{{Quantity: 1, UnitPrice: 10}}
	tax := &channelTax{}
	taxer := CatalogTaxer(struct{ plugincaps.CatalogLookupPort }{}, tax)
	for _, pricing := range []Pricing{cents, {Decimals: 2, Channel: plugincaps.TaxChannelPurchase}} {
		if _, err := Price(t.Context(), lines, 0, pricing, taxer); err != nil {
			t.Fatal(err)
		}
	}
	// A purchase order asks the taxer itself.
	if _, err := taxer(t.Context(), lines, []float64{10}, false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"sales", "purchase", "purchase"}; !slices.Equal(tax.asked, want) {
		t.Fatalf("channels = %v, want %v", tax.asked, want)
	}
	if lines[0].Channel != "" {
		t.Fatal("Price changed the caller's lines")
	}
}

func TestDiscountedNets(t *testing.T) {
	for _, tc := range []struct {
		decimals      int
		amount, first float64
	}{
		{0, 3, 2}, {2, 3.25, 3.24}, {3, 3.125, 3.124},
	} {
		lines := []float64{tc.amount, 0, tc.amount}
		got := DiscountedNets(lines, 1, tc.decimals)
		if got[0] != tc.first || got[1] != 0 || got[2] != tc.amount || lines[0] != tc.amount {
			t.Fatalf("%d decimals, original %v, got %v", tc.decimals, lines, got)
		}
	}
	if got := DiscountedNets([]float64{0, 0}, 1, 2); got[0] != 0 || got[1] != 0 {
		t.Fatalf("empty basis produced %v", got)
	}
}

// A line in packs is packs times the price of one, not its quantity times a
// unit price that cannot say a third of a cent.
func TestPriceLineInPacks(t *testing.T) {
	lines := []Line{{ProductID: "p1", Quantity: 700, UnitPrice: 10.0 / 7, PackQuantity: 100, PackPrice: 10, Discount: 10, DiscountType: "percent"}}
	got, err := Price(t.Context(), lines, 0, Pricing{Decimals: 2}, flatTaxer(10))
	if err != nil {
		t.Fatal(err)
	}
	if got.Subtotal != 900 || got.Tax != 90 || got.Total != 990 {
		t.Errorf("priced = %+v", got)
	}
}
