package service

import (
	"math"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// Scorecard grades, best first.
const (
	GradeA = "A" // 90 and over
	GradeB = "B" // 75 and over
	GradeC = "C" // 60 and over
	GradeD = "D" // below 60
)

// scoreThinOrders is how many orders a score must rest on before it is more
// than a first impression.
const scoreThinOrders = 3

// ScoreWeights are what each measure counts for in a supplier's score. A
// measure with nothing to go on is left out and the others share its weight.
type ScoreWeights struct {
	OnTime  float64 `json:"on_time"`
	InFull  float64 `json:"in_full"`
	Price   float64 `json:"price"`
	Quality float64 `json:"quality"`
}

// DefaultScoreWeights put delivery first: a late or short delivery stops
// work, a price difference is settled on the bill.
func DefaultScoreWeights() ScoreWeights {
	return ScoreWeights{OnTime: 40, InFull: 25, Price: 20, Quality: 15}
}

// ScoreOrder is a purchase order sent to a supplier. Days are midnight UTC of
// the company's calendar date; a zero day is not known.
type ScoreOrder struct {
	ID         string
	SupplierID string
	Issued     time.Time
	// Expected is the day the goods were promised for.
	Expected time.Time
	// Open: the order still expects goods.
	Open bool
	// Spend is the order's total in base currency.
	Spend float64
	// Lines is the quantity ordered on each order line, by line id.
	Lines map[string]float64
}

// ScoreReceiptLine is a quantity received against an order line; an empty
// OrderLineID is goods the receipt ties to the order but to no line.
type ScoreReceiptLine struct {
	OrderLineID string
	Quantity    float64
}

// ScoreReceipt is one goods receipt against an order.
type ScoreReceipt struct {
	OrderID string
	Day     time.Time
	Lines   []ScoreReceiptLine
	// Inspected is nil when no quality check was recorded, else its result.
	Inspected *bool
	// Discrepancy: the receipt notes that what came is not what was ordered.
	Discrepancy bool
}

// ScorePricing is a supplier's billed lines held against the prices ordered:
// how many could be compared and how many charged more.
type ScorePricing struct {
	SupplierID string
	Compared   int
	Above      int
}

// VendorScore is one supplier's delivery, price and quality record over the
// window. A rate is 0 to 100; nil when the window holds nothing to measure it
// from.
type VendorScore struct {
	SupplierID string `json:"supplier_id"`
	// Orders were issued in the window and Spend is their total; OrdersDue
	// were promised for a day in the window that has passed, and are what
	// delivery is measured on.
	Orders    int     `json:"orders"`
	Spend     float64 `json:"spend"`
	OrdersDue int     `json:"orders_due"`
	// OnTimeRate is the quantity received by the promised day over the
	// quantity ordered; InFullRate the quantity received at all.
	OnTimeRate *float64 `json:"on_time_rate"`
	InFullRate *float64 `json:"in_full_rate"`
	// LateDays is how late the quantity that came late was, on average.
	LateDays *float64 `json:"late_days"`
	// LeadTimeDays is the average days from order to receipt, by quantity.
	LeadTimeDays *float64 `json:"lead_time_days"`
	// OverdueOrders are past their promised day, still open and short;
	// OverdueQuantity is what they still owe.
	OverdueOrders   int     `json:"overdue_orders"`
	OverdueQuantity float64 `json:"overdue_quantity"`
	// PriceRate is the share of billed lines charged at the ordered price or
	// under it, of BilledLines compared.
	PriceRate   *float64 `json:"price_rate"`
	BilledLines int      `json:"billed_lines"`
	// QualityRate is the share of receipts with no failed inspection and no
	// discrepancy noted. nil unless the supplier's receipts record either:
	// silence is not a clean record.
	QualityRate *float64 `json:"quality_rate"`
	Receipts    int      `json:"receipts"`
	// Score is the weighted mean of the rates that could be measured, and
	// Grade its band; both empty when none could.
	Score *float64 `json:"score"`
	Grade string   `json:"grade"`
	// Thin: the score rests on fewer than three orders due.
	Thin bool `json:"thin"`
}

func gradeOf(score float64) string {
	switch {
	case score >= 90:
		return GradeA
	case score >= 75:
		return GradeB
	case score >= 60:
		return GradeC
	default:
		return GradeD
	}
}

func scoreDays(d time.Duration) float64 { return math.Round(d.Hours() / 24) }

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func ratePtr(part, whole float64) *float64 {
	if whole <= 0 {
		return nil
	}
	rate := round1(math.Min(1, math.Max(0, part/whole)) * 100)
	return &rate
}

// delivered is what an order got, by a day or at all.
type delivered struct {
	byLine map[string]float64
	loose  float64
}

func (r *delivered) add(line ScoreReceiptLine) {
	if line.Quantity <= 0 {
		return
	}
	if line.OrderLineID == "" {
		r.loose += line.Quantity
		return
	}
	if r.byLine == nil {
		r.byLine = map[string]float64{}
	}
	r.byLine[line.OrderLineID] += line.Quantity
}

// against is how much of what was ordered this covers. A line counts for no
// more than was ordered on it, so goods sent in excess of one line do not
// make up for another that came short; goods tied to no line fill whatever
// is still missing.
func (r *delivered) against(ordered map[string]float64) float64 {
	var total, want float64
	for id, quantity := range ordered {
		if quantity <= 0 {
			continue
		}
		want += quantity
		total += math.Min(quantity, r.byLine[id])
	}
	return total + math.Min(math.Max(0, want-total), r.loose)
}

// ScoreVendors scores every supplier with an order or a receipt in the window
// [from, today].
//
// Delivery is measured on the orders promised for a day in the window that
// has passed: on time is the quantity received by that day over the quantity
// ordered, in full the quantity received at all. An order with no promised
// day cannot be late and is left out of both. Price and quality come from the
// bills and receipts the caller found in the window. The score is the mean of
// the rates measured, by weight.
//
// Suppliers come worst score first, the unscored last, then by spend.
func ScoreVendors(orders []ScoreOrder, receipts []ScoreReceipt, pricing []ScorePricing, from, today time.Time, weights ScoreWeights) []VendorScore {
	type tally struct {
		score                                 VendorScore
		ordered, onTime, inFull               float64
		lateQuantity, lateDays                float64
		leadQuantity, leadDays                float64
		problems, compared, above, inspection int
	}
	tallies := map[string]*tally{}
	of := func(supplier string) *tally {
		t := tallies[supplier]
		if t == nil {
			t = &tally{score: VendorScore{SupplierID: supplier}}
			tallies[supplier] = t
		}
		return t
	}

	byOrder := map[string]ScoreOrder{}
	for _, order := range orders {
		if order.SupplierID == "" {
			continue
		}
		byOrder[order.ID] = order
		if !order.Issued.IsZero() && !order.Issued.Before(from) && !order.Issued.After(today) {
			t := of(order.SupplierID)
			t.score.Orders++
			t.score.Spend += order.Spend
		}
	}

	early := map[string]*delivered{}
	all := map[string]*delivered{}
	for _, receipt := range receipts {
		order, known := byOrder[receipt.OrderID]
		if !known || receipt.Day.IsZero() {
			continue
		}
		if all[order.ID] == nil {
			all[order.ID], early[order.ID] = &delivered{}, &delivered{}
		}
		inWindow := !receipt.Day.Before(from) && !receipt.Day.After(today)
		// A receipt outside the window still counts toward whether its order
		// was filled; it lists no supplier by itself.
		var t *tally
		if inWindow {
			t = of(order.SupplierID)
			t.score.Receipts++
			failed := receipt.Inspected != nil && !*receipt.Inspected
			if receipt.Inspected != nil || receipt.Discrepancy {
				t.inspection++
			}
			if failed || receipt.Discrepancy {
				t.problems++
			}
		}
		late := 0.0
		if !order.Expected.IsZero() && receipt.Day.After(order.Expected) {
			late = scoreDays(receipt.Day.Sub(order.Expected))
		}
		for _, line := range receipt.Lines {
			if line.Quantity <= 0 {
				continue
			}
			all[order.ID].add(line)
			if late == 0 {
				early[order.ID].add(line)
			}
			if !inWindow {
				continue
			}
			if late > 0 {
				t.lateQuantity += line.Quantity
				t.lateDays += line.Quantity * late
			}
			if !order.Issued.IsZero() && !receipt.Day.Before(order.Issued) {
				t.leadQuantity += line.Quantity
				t.leadDays += line.Quantity * scoreDays(receipt.Day.Sub(order.Issued))
			}
		}
	}

	for _, order := range byOrder {
		if order.Expected.IsZero() || order.Expected.Before(from) || !order.Expected.Before(today) {
			continue
		}
		var ordered float64
		for _, quantity := range order.Lines {
			ordered += math.Max(0, quantity)
		}
		if ordered <= 0 {
			continue
		}
		t := of(order.SupplierID)
		t.score.OrdersDue++
		t.ordered += ordered
		var got float64
		if all[order.ID] != nil {
			got = all[order.ID].against(order.Lines)
			t.onTime += early[order.ID].against(order.Lines)
		}
		t.inFull += got
		if short := ordered - got; order.Open && short > 1e-9 {
			t.score.OverdueOrders++
			t.score.OverdueQuantity += short
		}
	}

	for _, p := range pricing {
		if p.SupplierID == "" || p.Compared <= 0 {
			continue
		}
		t := of(p.SupplierID)
		t.compared += p.Compared
		t.above += min(p.Above, p.Compared)
	}

	out := make([]VendorScore, 0, len(tallies))
	for _, t := range tallies {
		s := t.score
		s.Spend = money.Round(s.Spend, money.MaxDecimals)
		s.OverdueQuantity = math.Round(s.OverdueQuantity*10000) / 10000
		s.OnTimeRate = ratePtr(t.onTime, t.ordered)
		s.InFullRate = ratePtr(t.inFull, t.ordered)
		if t.lateQuantity > 0 {
			days := round1(t.lateDays / t.lateQuantity)
			s.LateDays = &days
		}
		if t.leadQuantity > 0 {
			days := round1(t.leadDays / t.leadQuantity)
			s.LeadTimeDays = &days
		}
		s.BilledLines = t.compared
		s.PriceRate = ratePtr(float64(t.compared-t.above), float64(t.compared))
		if t.inspection > 0 {
			s.QualityRate = ratePtr(float64(s.Receipts-t.problems), float64(s.Receipts))
		}

		var sum, weight float64
		for _, part := range []struct {
			rate   *float64
			weight float64
		}{{s.OnTimeRate, weights.OnTime}, {s.InFullRate, weights.InFull}, {s.PriceRate, weights.Price}, {s.QualityRate, weights.Quality}} {
			if part.rate != nil && part.weight > 0 {
				sum += *part.rate * part.weight
				weight += part.weight
			}
		}
		if weight > 0 {
			score := round1(sum / weight)
			s.Score, s.Grade = &score, gradeOf(score)
			s.Thin = s.OrdersDue < scoreThinOrders
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case (a.Score == nil) != (b.Score == nil):
			return a.Score != nil
		case a.Score != nil && *a.Score != *b.Score:
			return *a.Score < *b.Score
		case a.Spend != b.Spend:
			return a.Spend > b.Spend
		default:
			return a.SupplierID < b.SupplierID
		}
	})
	return out
}
