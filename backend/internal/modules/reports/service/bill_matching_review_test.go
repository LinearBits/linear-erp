package service

import (
	"math"
	"testing"
)

func TestLessBilled_AReceiptBilledOnceLeavesNothingForASecondBill(t *testing.T) {
	receipt := []MatchReceiptLine{received("paper", 10, 100, 12), received("ink", 5, 20, 5)}
	left := LessBilled(receipt, []MatchBillLine{billedLine("paper", 10, 100), billedLine("toner", 3, 45)})
	if left[0].Quantity != 0 || left[0].UnitPrice != 100 || left[0].Ordered != 12 || left[1].Quantity != 5 {
		t.Fatalf("left = %+v, want the paper used up and the ink untouched", left)
	}
	if receipt[0].Quantity != 10 {
		t.Fatal("the receipt's own lines were changed")
	}
	// A second bill for the same ten is all over-billed, at the right price.
	second := MatchLines([]MatchBillLine{billedLine("paper", 10, 100)}, left, MatchTolerance{}, 2)
	paper := second.Lines[0]
	if second.Verdict != MatchQuantity || paper.Received != 0 || paper.OrderedPrice != 100 ||
		len(paper.Issues) != 1 || paper.Issues[0] != IssueOverBilled {
		t.Fatalf("second bill = %+v", second)
	}
	// Two part bills of six each: the second finds four left.
	part := LessBilled(receipt, []MatchBillLine{billedLine("paper", 6, 100)})
	if got := MatchLines([]MatchBillLine{billedLine("paper", 6, 100)}, part, MatchTolerance{}, 2); got.Lines[0].Received != 4 ||
		got.Lines[0].Issues[0] != IssueOverBilled {
		t.Fatalf("second part bill = %+v", got.Lines[0])
	}
	// More billed before than was received never leaves a negative quantity.
	if over := LessBilled(receipt, []MatchBillLine{billedLine("paper", 99, 100)}); over[0].Quantity != 0 {
		t.Fatalf("over = %+v", over[0])
	}
	if same := LessBilled(receipt, nil); len(same) != 2 || same[0].Quantity != 10 {
		t.Fatalf("no earlier bills = %+v", same)
	}
}

func TestReceiptMatchUsesAllocatedNetPrice(t *testing.T) {
	record := map[string]any{"items": []any{map[string]any{
		"product_id": "paper", "quantity": 1, "unit_cost": 1.0 / 3, "bill_amount": 0.34,
	}}}
	if match := MatchLines([]MatchBillLine{billedLine("paper", 1, 0.34)}, receiptLines(record, nil), MatchTolerance{}, 2); match.Verdict != MatchOK || match.Variance != 0 {
		t.Fatalf("allocated bill match = %+v", match)
	}
	item := record["items"].([]any)[0].(map[string]any)
	item["bill_unit_price"], item["bill_amount"] = 0.4, 0.4
	if lines := receiptLines(record, nil); lines[0].UnitPrice != 1.0/3 {
		t.Fatalf("the tax-inclusive amount changed the net comparison basis: %+v", lines)
	}
}

// A unit price is on the basis a receipt's cost is on: before tax, after the
// line's discount and its share of the bill's header discount.
func TestBillLines_PriceIsOnTheReceiptsBasis(t *testing.T) {
	price := func(row map[string]any) float64 {
		t.Helper()
		lines := billLines(row)
		if len(lines) == 0 {
			t.Fatalf("no lines read from %v", row)
		}
		return math.Round(lines[0].UnitPrice*10000) / 10000
	}
	item := func(fields map[string]any) []any { return []any{fields} }

	plain := map[string]any{"items": item(map[string]any{"product_id": "p", "quantity": 10, "unit_price": 100})}
	if got := price(plain); got != 100 {
		t.Errorf("plain line = %v", got)
	}
	// Supplier prices include 14% tax: finance's subtotal has it taken out.
	inclusive := map[string]any{"items": item(map[string]any{"product_id": "p", "quantity": 10, "unit_price": 114, "subtotal": 1000})}
	if got := price(inclusive); got != 100 {
		t.Errorf("tax-inclusive line = %v, want the 100 before tax", got)
	}
	// 10 at 100 less a header discount of 50: 95 each, as the order's 5% off.
	header := map[string]any{"discount": 50, "items": item(map[string]any{"product_id": "p", "quantity": 10, "unit_price": 100, "subtotal": 1000})}
	if got := price(header); got != 95 {
		t.Errorf("header discount = %v, want 95", got)
	}
	// A percentage off the line, with no subtotal priced yet.
	percent := map[string]any{"items": item(map[string]any{"product_id": "p", "quantity": 4, "unit_price": 50, "discount": 10, "discount_type": "percent"})}
	if got := price(percent); got != 45 {
		t.Errorf("10%% off the line = %v, want 45", got)
	}
	// The header discount is shared by value across the lines.
	two := map[string]any{"discount": 30, "items": []any{
		map[string]any{"product_id": "a", "quantity": 1, "unit_price": 200},
		map[string]any{"product_id": "b", "quantity": 2, "unit_price": 50},
	}}
	lines := billLines(two)
	if len(lines) != 2 || lines[0].UnitPrice != 180 || lines[1].UnitPrice != 45 {
		t.Errorf("shared header discount = %+v, want 180 and 45", lines)
	}
	if empty := billLines(map[string]any{"items": []any{"junk", map[string]any{"product_id": "z", "quantity": 0, "unit_price": 9}}}); len(empty) != 1 || empty[0].UnitPrice != 0 {
		t.Errorf("a line of nothing = %+v", empty)
	}
}

// Rounding is a few thousandths on a line; four thousandths a unit on a
// hundred thousand units is 400.
func TestMatchLines_ASmallPriceRiseOnALargeQuantityIsARise(t *testing.T) {
	bill := []MatchBillLine{billedLine("screws", 100000, 0.014)}
	receipt := []MatchReceiptLine{received("screws", 100000, 0.010, 100000)}
	got := MatchLines(bill, receipt, MatchTolerance{}, 2)
	if got.Verdict != MatchPrice || got.Variance != 400 || got.Lines[0].Issues[0] != IssuePriceAbove {
		t.Fatalf("0.010 billed at 0.014 = %+v", got)
	}
	// The same four thousandths on one box is rounding.
	one := MatchLines([]MatchBillLine{billedLine("box", 1, 12.004)}, []MatchReceiptLine{received("box", 1, 12, 1)}, MatchTolerance{}, 2)
	if one.Verdict != MatchOK {
		t.Fatalf("12.00 billed at 12.004 = %+v", one)
	}
	// A tolerance is a share of the line's value.
	within := MatchLines(bill, receipt, MatchTolerance{PricePercent: 50}, 2)
	if within.Verdict != MatchOK {
		t.Fatalf("40%% over with 50%% allowed = %+v", within)
	}
}

// A receipt that falls outside the window says whether its order was filled;
// it does not list its supplier in a window nothing else of theirs is in.
func TestScoreVendors_AnOldReceiptAloneListsNobody(t *testing.T) {
	orders := []ScoreOrder{sentOrder("old", "past", "2026-01-10", "2026-02-01", 500, map[string]float64{"l": 10})}
	receipts := []ScoreReceipt{goods("old", "2026-02-01", of("l", 10))}
	if scores := ScoreVendors(orders, receipts, nil, scoreFrom, scoreToday, DefaultScoreWeights()); len(scores) != 0 {
		t.Fatalf("scores = %+v, want nobody", scores)
	}
	// Promised before the window, delivered inside it: the late delivery and
	// its inspection are this window's, though the order is not due in it.
	failed := false
	late := goods("old", "2026-07-01", of("l", 10))
	late.Inspected = &failed
	scores := ScoreVendors(orders, []ScoreReceipt{late}, []ScorePricing{{SupplierID: "past", Compared: 2, Above: 2}}, scoreFrom, scoreToday, DefaultScoreWeights())
	if len(scores) != 1 || scores[0].OrdersDue != 0 || scores[0].Receipts != 1 || scores[0].OnTimeRate != nil {
		t.Fatalf("scores = %+v", scores)
	}
	rate(t, "late days", scores[0].LateDays, 150)
	rate(t, "quality", scores[0].QualityRate, 0)
	rate(t, "price", scores[0].PriceRate, 0)
}
