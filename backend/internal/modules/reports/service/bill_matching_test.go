package service

import (
	"reflect"
	"testing"
)

func received(product string, qty, price, ordered float64) MatchReceiptLine {
	return MatchReceiptLine{ProductID: product, Description: "Product " + product, Quantity: qty, UnitPrice: price, Ordered: ordered}
}

func billedLine(product string, qty, price float64) MatchBillLine {
	return MatchBillLine{ProductID: product, Description: "Product " + product, Quantity: qty, UnitPrice: price}
}

func issuesOf(match LinesMatch) map[string][]string {
	out := map[string][]string{}
	for _, line := range match.Lines {
		out[line.ProductID+line.Description] = line.Issues
	}
	return out
}

func TestMatchLines_ABillThatSaysWhatWasReceivedMatches(t *testing.T) {
	got := MatchLines(
		[]MatchBillLine{billedLine("a", 10, 120.5), billedLine("b", 3, 9.999)},
		[]MatchReceiptLine{received("a", 10, 120.5, 12), received("b", 3, 10, 3)},
		MatchTolerance{}, 2,
	)
	if got.Verdict != MatchOK || got.Billed != 1235 || got.Expected != 1235 || got.Variance != 0 {
		t.Fatalf("match = %+v", got)
	}
	want := LineMatch{
		ProductID: "a", Description: "Product a", Ordered: 12, Received: 10, Billed: 10,
		OrderedPrice: 120.5, BilledPrice: 120.5, Issues: []string{},
	}
	if !reflect.DeepEqual(got.Lines[0], want) {
		t.Errorf("line = %+v\nwant %+v", got.Lines[0], want)
	}
	// A price that differs by rounding alone is the same price.
	if len(got.Lines[1].Issues) != 0 {
		t.Errorf("rounding flagged: %+v", got.Lines[1])
	}
}

func TestMatchLines_Exceptions(t *testing.T) {
	receipt := []MatchReceiptLine{received("a", 10, 100, 10), received("b", 5, 20, 5)}
	cases := map[string]struct {
		bill      []MatchBillLine
		tolerance MatchTolerance
		verdict   string
		issues    map[string][]string
		variance  float64
	}{
		"billed above the ordered price": {
			bill: []MatchBillLine{billedLine("a", 10, 103), billedLine("b", 5, 20)}, verdict: MatchPrice,
			issues: map[string][]string{"aProduct a": {IssuePriceAbove}, "bProduct b": {}}, variance: 30,
		},
		"a price within tolerance": {
			bill: []MatchBillLine{billedLine("a", 10, 103), billedLine("b", 5, 20)}, tolerance: MatchTolerance{PricePercent: 3},
			verdict: MatchOK, issues: map[string][]string{"aProduct a": {}, "bProduct b": {}}, variance: 30,
		},
		"billed below the ordered price": {
			bill: []MatchBillLine{billedLine("a", 10, 90), billedLine("b", 5, 20)}, verdict: MatchPrice,
			issues: map[string][]string{"aProduct a": {IssuePriceBelow}, "bProduct b": {}}, variance: -100,
		},
		"billed for more than was received": {
			bill: []MatchBillLine{billedLine("a", 12, 100), billedLine("b", 5, 20)}, verdict: MatchQuantity,
			issues: map[string][]string{"aProduct a": {IssueOverBilled}, "bProduct b": {}}, variance: 200,
		},
		"an over-billing within tolerance": {
			bill: []MatchBillLine{billedLine("a", 10.4, 100), billedLine("b", 5, 20)}, tolerance: MatchTolerance{QuantityPercent: 5},
			verdict: MatchOK, issues: map[string][]string{"aProduct a": {}, "bProduct b": {}}, variance: 40,
		},
		"billed short is noted, not an exception": {
			bill: []MatchBillLine{billedLine("a", 6, 100), billedLine("b", 5, 20)}, verdict: MatchOK,
			issues: map[string][]string{"aProduct a": {IssueUnderBilled}, "bProduct b": {}}, variance: -400,
		},
		"both at once": {
			bill: []MatchBillLine{billedLine("a", 12, 110), billedLine("b", 5, 20)}, verdict: MatchPriceQuantity,
			issues: map[string][]string{"aProduct a": {IssueOverBilled, IssuePriceAbove}, "bProduct b": {}}, variance: 320,
		},
		"a line that was never received": {
			bill: []MatchBillLine{billedLine("a", 10, 100), billedLine("b", 5, 20), billedLine("c", 1, 75)}, verdict: MatchQuantity,
			issues: map[string][]string{"aProduct a": {}, "bProduct b": {}, "cProduct c": {IssueNotReceived}}, variance: 75,
		},
		"a received line left off the bill": {
			bill: []MatchBillLine{billedLine("a", 10, 100)}, verdict: MatchOK,
			issues: map[string][]string{"aProduct a": {}, "bProduct b": {IssueNotBilled}}, variance: -100,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := MatchLines(tc.bill, receipt, tc.tolerance, 2)
			if got.Verdict != tc.verdict || got.Variance != tc.variance {
				t.Errorf("verdict %q, variance %v; want %q, %v", got.Verdict, got.Variance, tc.verdict, tc.variance)
			}
			if !reflect.DeepEqual(issuesOf(got), tc.issues) {
				t.Errorf("issues = %v, want %v", issuesOf(got), tc.issues)
			}
		})
	}
}

func TestMatchLines_PairsSplitLinesAndLinesWithoutAProduct(t *testing.T) {
	got := MatchLines(
		[]MatchBillLine{
			// One product billed on two lines at two prices: 10 at an average of 101.
			billedLine("a", 4, 100), billedLine("a", 6, 101.6667),
			{Description: "  Delivery   CHARGE ", Quantity: 1, UnitPrice: 95},
			{ProductID: "v", VariantID: "red", Description: "Shirt", Quantity: 2, UnitPrice: 30},
		},
		[]MatchReceiptLine{
			received("a", 10, 100, 10),
			{Description: "delivery charge", Quantity: 1, UnitPrice: 95},
			// The same product in another variant is another line.
			{ProductID: "v", VariantID: "blue", Description: "Shirt", Quantity: 2, UnitPrice: 30},
		},
		MatchTolerance{PricePercent: 2}, 2,
	)
	if got.Verdict != MatchQuantity {
		t.Fatalf("verdict = %q: %+v", got.Verdict, got.Lines)
	}
	byIssue := map[string]int{}
	for _, line := range got.Lines {
		for _, issue := range line.Issues {
			byIssue[issue]++
		}
		if line.ProductID == "a" && (line.Billed != 10 || line.BilledPrice != 101 || line.Exception) {
			t.Errorf("split line = %+v, want 10 at 101 within 2%%", line)
		}
		if line.ProductID == "" && len(line.Issues) != 0 {
			t.Errorf("the delivery line did not pair by its description: %+v", line)
		}
	}
	if byIssue[IssueNotReceived] != 1 || byIssue[IssueNotBilled] != 1 || len(byIssue) != 2 {
		t.Errorf("issues = %v, want the red shirt not received and the blue one not billed", byIssue)
	}
	// Exceptions come first.
	if !got.Lines[0].Exception || got.Lines[len(got.Lines)-1].Exception {
		t.Errorf("order = %+v", got.Lines)
	}
}

func TestMatchLines_NothingOnEitherSide(t *testing.T) {
	got := MatchLines(nil, nil, MatchTolerance{}, 2)
	if got.Verdict != MatchOK || len(got.Lines) != 0 || got.Lines == nil {
		t.Errorf("empty match = %+v", got)
	}
	free := MatchLines([]MatchBillLine{billedLine("a", 0, 50)}, []MatchReceiptLine{received("a", 0, 50, 5)}, MatchTolerance{}, 2)
	if free.Verdict != MatchOK || free.Variance != 0 {
		t.Errorf("zero quantities = %+v", free)
	}
}

func TestMatchLinesRoundsToTheBillCurrency(t *testing.T) {
	bill, receipt := []MatchBillLine{billedLine("a", 1, 12.345)}, []MatchReceiptLine{received("a", 1, 12.3, 1)}
	if got := MatchLines(bill, receipt, MatchTolerance{}, 3); got.Billed != 12.345 || got.Variance != 0.045 {
		t.Fatalf("dinar bill = %+v", got)
	}
	if got := MatchLines([]MatchBillLine{billedLine("a", 3, 33.4)}, []MatchReceiptLine{received("a", 3, 33, 3)}, MatchTolerance{}, 0); got.Billed != 100 || got.Expected != 99 {
		t.Fatalf("yen bill = %+v", got)
	}
}
