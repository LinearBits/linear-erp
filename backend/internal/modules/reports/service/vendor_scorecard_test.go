package service

import "testing"

var (
	scoreToday = cd("2026-12-01")
	scoreFrom  = cd("2026-06-04") // 180 days
)

func sentOrder(id, supplier, issued, expected string, spend float64, lines map[string]float64) ScoreOrder {
	order := ScoreOrder{ID: id, SupplierID: supplier, Issued: cd(issued), Spend: spend, Lines: lines}
	if expected != "" {
		order.Expected = cd(expected)
	}
	return order
}

func goods(order, day string, lines ...ScoreReceiptLine) ScoreReceipt {
	return ScoreReceipt{OrderID: order, Day: cd(day), Lines: lines}
}

func of(line string, quantity float64) ScoreReceiptLine {
	return ScoreReceiptLine{OrderLineID: line, Quantity: quantity}
}

func scoreOf(t *testing.T, scores []VendorScore, supplier string) VendorScore {
	t.Helper()
	for _, s := range scores {
		if s.SupplierID == supplier {
			return s
		}
	}
	t.Fatalf("no score for %q among %d", supplier, len(scores))
	return VendorScore{}
}

func rate(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s = %v, want %v", name, derefRate(got), want)
	}
}

func derefRate(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func TestScoreVendors_DeliveryIsMeasuredOnWhatWasPromised(t *testing.T) {
	passed, failed := true, false
	orders := []ScoreOrder{
		// 100 promised for 1 September: 60 came on the day, 30 ten days late, 10 never.
		sentOrder("po-1", "mill", "2026-08-10", "2026-09-01", 1000, map[string]float64{"l1": 100}),
		// 50 promised for 1 October, all three days early.
		sentOrder("po-2", "mill", "2026-09-10", "2026-10-01", 500, map[string]float64{"l2": 50}),
		// Promised for next week: not due yet, so not measured; its spend counts.
		sentOrder("po-3", "mill", "2026-11-20", "2026-12-08", 300, map[string]float64{"l3": 30}),
		// No promised day: cannot be late.
		sentOrder("po-4", "mill", "2026-10-05", "", 200, map[string]float64{"l4": 20}),
	}
	orders[0].Open = true
	receipts := []ScoreReceipt{
		goods("po-1", "2026-09-01", of("l1", 60)),
		goods("po-1", "2026-09-11", of("l1", 30)),
		goods("po-2", "2026-09-28", of("l2", 50)),
		goods("po-4", "2026-10-15", of("l4", 20)),
	}
	receipts[1].Inspected = &failed
	receipts[2].Inspected = &passed
	pricing := []ScorePricing{{SupplierID: "mill", Compared: 10, Above: 1}}

	scores := ScoreVendors(orders, receipts, pricing, scoreFrom, scoreToday, DefaultScoreWeights())
	if len(scores) != 1 {
		t.Fatalf("scored %d suppliers, want 1", len(scores))
	}
	mill := scores[0]
	if mill.Orders != 4 || mill.Spend != 2000 || mill.OrdersDue != 2 || mill.Receipts != 4 {
		t.Fatalf("mill = %+v", mill)
	}
	// 110 of the 150 due came by the promised day; 140 came at all.
	rate(t, "on time", mill.OnTimeRate, 73.3)
	rate(t, "in full", mill.InFullRate, 93.3)
	rate(t, "late days", mill.LateDays, 10)
	// Order to receipt, by quantity: 60×22 + 30×32 + 50×18 + 20×10 over 160.
	rate(t, "lead time", mill.LeadTimeDays, 21.1)
	if mill.OverdueOrders != 1 || mill.OverdueQuantity != 10 {
		t.Fatalf("overdue = %d orders, %v units; want the 10 still owed on po-1", mill.OverdueOrders, mill.OverdueQuantity)
	}
	rate(t, "price", mill.PriceRate, 90)
	// One receipt of four failed inspection.
	rate(t, "quality", mill.QualityRate, 75)
	// (73.3×40 + 93.3×25 + 90×20 + 75×15) / 100.
	rate(t, "score", mill.Score, 81.9)
	if mill.Grade != GradeB || !mill.Thin {
		t.Fatalf("grade %s, thin %t; want B on two orders due", mill.Grade, mill.Thin)
	}
}

func TestScoreVendors_ASurplusOnOneLineDoesNotCoverAShortfallOnAnother(t *testing.T) {
	orders := []ScoreOrder{sentOrder("po", "v", "2026-08-01", "2026-09-01", 100, map[string]float64{"a": 10, "b": 10})}
	receipts := []ScoreReceipt{goods("po", "2026-08-30", of("a", 25), of("b", 4))}
	v := scoreOf(t, ScoreVendors(orders, receipts, nil, scoreFrom, scoreToday, DefaultScoreWeights()), "v")
	rate(t, "in full", v.InFullRate, 70)

	// Goods tied to the order but to no line fill what is missing, and no more.
	receipts = append(receipts, goods("po", "2026-08-31", of("", 100)))
	v = scoreOf(t, ScoreVendors(orders, receipts, nil, scoreFrom, scoreToday, DefaultScoreWeights()), "v")
	rate(t, "in full with loose goods", v.InFullRate, 100)
	rate(t, "on time with loose goods", v.OnTimeRate, 100)
}

func TestScoreVendors_SaysNothingWhereThereIsNothingToMeasure(t *testing.T) {
	orders := []ScoreOrder{
		// Not due yet: no delivery to judge.
		sentOrder("po-new", "new", "2026-11-25", "2026-12-20", 900, map[string]float64{"l": 9}),
		// Due, received, nothing recorded at inspection and no bill.
		sentOrder("po-plain", "plain", "2026-07-01", "2026-07-20", 100, map[string]float64{"p": 10}),
	}
	receipts := []ScoreReceipt{goods("po-plain", "2026-07-20", of("p", 10))}
	scores := ScoreVendors(orders, receipts, nil, scoreFrom, scoreToday, DefaultScoreWeights())

	fresh := scoreOf(t, scores, "new")
	if fresh.Score != nil || fresh.Grade != "" || fresh.OnTimeRate != nil || fresh.Thin {
		t.Fatalf("a supplier with nothing due = %+v, want no score", fresh)
	}
	plain := scoreOf(t, scores, "plain")
	// Silence at inspection is not a clean record; no bill, no price rate.
	if plain.QualityRate != nil || plain.PriceRate != nil {
		t.Fatalf("plain = %+v, want no quality or price rate", plain)
	}
	// Delivery alone carries the score.
	rate(t, "score", plain.Score, 100)
	if plain.Grade != GradeA {
		t.Fatalf("grade = %s", plain.Grade)
	}
	// The scored come first, the unscored last.
	if scores[0].SupplierID != "plain" || scores[1].SupplierID != "new" {
		t.Fatalf("order = %s, %s", scores[0].SupplierID, scores[1].SupplierID)
	}
}

func TestScoreVendors_OrdersTheWorstFirstAndKeepsTheWindow(t *testing.T) {
	orders := []ScoreOrder{
		sentOrder("good", "good", "2026-08-01", "2026-09-01", 100, map[string]float64{"g": 10}),
		sentOrder("poor", "poor", "2026-08-01", "2026-09-01", 5000, map[string]float64{"p": 10}),
		// Promised before the window and placed before it: outside.
		sentOrder("old", "old", "2026-03-01", "2026-04-01", 700, map[string]float64{"o": 10}),
		// A receipt against an order nobody listed is ignored.
	}
	receipts := []ScoreReceipt{
		goods("good", "2026-09-01", of("g", 10)),
		goods("poor", "2026-10-01", of("p", 5)),
		goods("ghost", "2026-10-01", of("x", 5)),
		{OrderID: "good", Lines: []ScoreReceiptLine{of("g", 99)}}, // undated
	}
	scores := ScoreVendors(orders, receipts, []ScorePricing{{SupplierID: "", Compared: 3}}, scoreFrom, scoreToday, DefaultScoreWeights())
	if len(scores) != 2 || scores[0].SupplierID != "poor" || scores[1].SupplierID != "good" {
		t.Fatalf("scores = %+v, want poor then good", scores)
	}
	poor := scores[0]
	rate(t, "poor on time", poor.OnTimeRate, 0)
	rate(t, "poor in full", poor.InFullRate, 50)
	// (0×40 + 50×25) / 65.
	rate(t, "poor score", poor.Score, 19.2)
	if poor.Grade != GradeD {
		t.Fatalf("grade = %s", poor.Grade)
	}
	// The order is closed (not open): what it never sent is not chased.
	if poor.OverdueOrders != 0 {
		t.Fatalf("overdue orders = %d", poor.OverdueOrders)
	}
}

func TestGradeOf(t *testing.T) {
	for score, want := range map[float64]string{100: GradeA, 90: GradeA, 89.9: GradeB, 75: GradeB, 74.9: GradeC, 60: GradeC, 59.9: GradeD, 0: GradeD} {
		if got := gradeOf(score); got != want {
			t.Errorf("gradeOf(%v) = %s, want %s", score, got, want)
		}
	}
}
