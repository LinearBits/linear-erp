package service

import (
	"math"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// Customer value segments, from how recently, how often and how much a
// customer bought.
const (
	SegmentChampions      = "champions"       // bought lately, often, and a lot
	SegmentLoyal          = "loyal"           // buy often or a lot, and still do
	SegmentNew            = "new"             // first purchase lately
	SegmentPromising      = "promising"       // bought lately, little so far
	SegmentNeedsAttention = "needs_attention" // middling on all three, starting to slip
	SegmentAtRisk         = "at_risk"         // used to buy often or a lot, not lately
	SegmentLost           = "lost"            // little, and long ago
)

// ValueSegments lists every segment, best first.
var ValueSegments = []string{
	SegmentChampions, SegmentLoyal, SegmentNew, SegmentPromising,
	SegmentNeedsAttention, SegmentAtRisk, SegmentLost,
}

// Churn risk levels: how overdue the customer's next purchase is against
// their own rhythm.
const (
	RiskLow    = "low"
	RiskMedium = "medium"
	RiskHigh   = "high"

	// A purchase 1.5 times later than usual is a warning; three times, the
	// customer has most likely gone.
	riskMediumRatio = 1.5
	riskHighRatio   = 3.0

	// rhythmWeight is how many gaps' worth of the typical customer's rhythm a
	// customer's own is blended with. Two purchases a day apart do not make a
	// daily buyer: with one gap to go on, the typical rhythm counts double.
	rhythmWeight = 2.0
)

// Purchases is what one customer bought in the window. Days are midnight UTC
// of the company's calendar date.
type Purchases struct {
	CustomerID string
	// Orders is how many sales counted; Spent their takings less refunds.
	Orders int
	Spent  float64
	First  time.Time
	Last   time.Time
}

// CustomerScore is one customer's standing.
type CustomerScore struct {
	CustomerID string  `json:"customer_id"`
	Orders     int     `json:"orders"`
	Spent      float64 `json:"spent"`
	// AverageOrder is Spent over Orders.
	AverageOrder float64 `json:"average_order"`
	FirstOrder   string  `json:"first_order"`
	LastOrder    string  `json:"last_order"`
	// RecencyDays is the days since the last purchase.
	RecencyDays int `json:"recency_days"`
	// Recency, Frequency and Monetary are 1 to 5 against the other customers
	// who bought in the window: 5 is the best fifth.
	Recency   int    `json:"recency"`
	Frequency int    `json:"frequency"`
	Monetary  int    `json:"monetary"`
	Segment   string `json:"segment"`
	// UsualGapDays is the customer's own average days between purchases,
	// blended with the typical customer's while they have bought only a few
	// times (the typical customer's alone when they bought once).
	// ExpectedNext is the day their next purchase was due by that rhythm.
	UsualGapDays float64 `json:"usual_gap_days"`
	ExpectedNext string  `json:"expected_next"`
	// OverdueRatio is RecencyDays over UsualGapDays: above 1 the purchase is
	// late. ChurnRisk reads it as low, medium or high.
	OverdueRatio float64 `json:"overdue_ratio"`
	ChurnRisk    string  `json:"churn_risk"`
}

// SegmentSummary is one segment's size and worth.
type SegmentSummary struct {
	Segment   string  `json:"segment"`
	Customers int     `json:"customers"`
	Spent     float64 `json:"spent"`
	// Share is the segment's part of all the takings, 0 to 100.
	Share float64 `json:"share"`
}

// InsightSummary is the customer base at a glance.
type InsightSummary struct {
	// Customers bought at least once in the window; Repeat more than once.
	Customers int     `json:"customers"`
	Repeat    int     `json:"repeat"`
	Spent     float64 `json:"spent"`
	// RepeatRate is Repeat over Customers, 0 to 100.
	RepeatRate float64 `json:"repeat_rate"`
	// AverageOrder is the takings over the orders.
	AverageOrder float64 `json:"average_order"`
	// TopFifthShare is the part of the takings the best-spending fifth of
	// customers brought, 0 to 100: how concentrated the business is.
	TopFifthShare float64 `json:"top_fifth_share"`
	// TypicalGapDays is the median days between a repeat customer's purchases.
	TypicalGapDays float64 `json:"typical_gap_days"`
	// AtRiskSpent is what the customers at medium or high churn risk spent
	// in the window: the takings that are in doubt.
	AtRiskSpent     float64          `json:"at_risk_spent"`
	AtRiskCustomers int              `json:"at_risk_customers"`
	Segments        []SegmentSummary `json:"segments"`
}

func insightDay(t time.Time) string { return t.Format("2006-01-02") }

func roundHundredths(v float64) float64 { return math.Round(v*100) / 100 }

// fifths scores values 1 to 5 by rank: the score of a value is the fifth its
// rank falls in, equal values sharing the score of the middle rank among
// them. (The best rank would hand a large tied group, such as everyone who
// bought once, the score of the few just ahead of it.) higherIsBetter picks
// which end earns 5.
func fifths(values []float64, higherIsBetter bool) []int {
	n := len(values)
	out := make([]int, n)
	if n == 0 {
		return out
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		if higherIsBetter {
			return values[order[a]] > values[order[b]]
		}
		return values[order[a]] < values[order[b]]
	})
	for rank := 0; rank < n; {
		end := rank
		for end+1 < n && values[order[end+1]] == values[order[rank]] {
			end++
		}
		// rank 0 is the best: the best fifth scores 5.
		score := 5 - (rank+end)*5/(2*n)
		for i := rank; i <= end; i++ {
			out[order[i]] = score
		}
		rank = end + 1
	}
	return out
}

// segmentOf places a customer on the recency × value grid, where value is the
// better of how often and how much they buy, and then holds the result to the
// customer's own rhythm. The grid ranks customers against each other, so in a
// small or quiet base someone who stopped buying months ago can still rank
// near the top; risk says whether their next purchase is late. At high risk
// nobody is a good customer any more: at risk when they were worth something,
// lost otherwise. At medium risk the good segments become needs attention.
func segmentOf(recency, frequency, monetary, orders int, risk string) string {
	value := max(frequency, monetary)
	if risk == RiskHigh {
		if value >= 3 {
			return SegmentAtRisk
		}
		return SegmentLost
	}
	base := SegmentLost
	switch {
	case recency >= 4 && frequency >= 4 && monetary >= 4:
		base = SegmentChampions
	case recency >= 4 && orders <= 1:
		base = SegmentNew
	case recency >= 3 && value >= 4:
		base = SegmentLoyal
	case recency >= 4:
		base = SegmentPromising
	case recency == 3:
		base = SegmentNeedsAttention
	case value >= 3:
		base = SegmentAtRisk
	}
	if risk == RiskMedium {
		switch base {
		case SegmentChampions, SegmentLoyal, SegmentNew, SegmentPromising:
			return SegmentNeedsAttention
		}
	}
	return base
}

func medianOf(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// ScoreCustomers scores every customer who bought in the window and sums the
// base up.
//
// Recency, frequency and spend are each scored 1 to 5 by rank among these
// customers; a customer who bought once scores 1 for frequency whatever the
// others did. Churn risk compares the days since the last purchase with the
// customer's rhythm: their own average gap between purchases, blended with
// the typical gap of the repeat customers (rhythmWeight) so that a few close
// purchases do not make every later week look late. A customer who bought
// once is held to the typical gap (the window's length when nobody bought
// twice). The three scores and the risk together place the customer in a
// segment (see segmentOf). Shares are of the money that came in: a customer
// refunded more than they paid counts for nothing, not for less than
// nothing. The scores come back best customers first: by segment, then by
// spend. Money is rounded to the company currency's decimals.
func ScoreCustomers(purchases []Purchases, today time.Time, windowDays, decimals int) ([]CustomerScore, InsightSummary) {
	amount := func(v float64) float64 { return money.Round(v, decimals) }
	var kept []Purchases
	for _, p := range purchases {
		if p.CustomerID != "" && p.Orders > 0 && !p.Last.IsZero() {
			kept = append(kept, p)
		}
	}
	summary := InsightSummary{Segments: make([]SegmentSummary, 0, len(ValueSegments))}
	n := len(kept)
	if n == 0 {
		for _, s := range ValueSegments {
			summary.Segments = append(summary.Segments, SegmentSummary{Segment: s})
		}
		return []CustomerScore{}, summary
	}

	recencyDays := make([]float64, n)
	orders := make([]float64, n)
	spent := make([]float64, n)
	var gaps []float64
	for i, p := range kept {
		recencyDays[i] = math.Max(0, math.Round(today.Sub(p.Last).Hours()/24))
		orders[i] = float64(p.Orders)
		spent[i] = p.Spent
		if p.Orders > 1 && p.Last.After(p.First) {
			gaps = append(gaps, p.Last.Sub(p.First).Hours()/24/float64(p.Orders-1))
		}
	}
	sort.Float64s(gaps)
	typicalGap := medianOf(gaps)
	if typicalGap <= 0 {
		typicalGap = float64(max(windowDays, 1))
	}
	r := fifths(recencyDays, false)
	f := fifths(orders, true)
	m := fifths(spent, true)

	scores := make([]CustomerScore, n)
	bySegment := map[string]*SegmentSummary{}
	takings := map[string]float64{}
	var totalOrders int
	var totalTakings float64
	for i, p := range kept {
		if p.Orders <= 1 {
			// One purchase shows no habit of buying.
			f[i] = 1
		}
		gap := typicalGap
		if p.Orders > 1 && p.Last.After(p.First) {
			gaps := float64(p.Orders - 1)
			own := p.Last.Sub(p.First).Hours() / 24 / gaps
			gap = (own*gaps + typicalGap*rhythmWeight) / (gaps + rhythmWeight)
		}
		ratio := recencyDays[i] / math.Max(gap, 1)
		risk := RiskLow
		switch {
		case ratio >= riskHighRatio:
			risk = RiskHigh
		case ratio >= riskMediumRatio:
			risk = RiskMedium
		}
		s := CustomerScore{
			CustomerID: p.CustomerID, Orders: p.Orders, Spent: amount(p.Spent),
			AverageOrder: amount(p.Spent / float64(p.Orders)),
			FirstOrder:   insightDay(p.First), LastOrder: insightDay(p.Last),
			RecencyDays: int(recencyDays[i]), Recency: r[i], Frequency: f[i], Monetary: m[i],
			Segment:      segmentOf(r[i], f[i], m[i], p.Orders, risk),
			UsualGapDays: roundHundredths(gap),
			ExpectedNext: insightDay(p.Last.AddDate(0, 0, int(math.Round(gap)))),
			OverdueRatio: roundHundredths(ratio), ChurnRisk: risk,
		}
		scores[i] = s
		summary.Spent += p.Spent
		totalOrders += p.Orders
		if p.Orders > 1 {
			summary.Repeat++
		}
		if risk != RiskLow {
			summary.AtRiskCustomers++
			summary.AtRiskSpent += p.Spent
		}
		seg := bySegment[s.Segment]
		if seg == nil {
			seg = &SegmentSummary{Segment: s.Segment}
			bySegment[s.Segment] = seg
		}
		seg.Customers++
		seg.Spent += p.Spent
		takings[s.Segment] += math.Max(0, p.Spent)
		totalTakings += math.Max(0, p.Spent)
	}

	// How much the best-spending fifth brought in.
	bySpend := append([]float64(nil), spent...)
	sort.Sort(sort.Reverse(sort.Float64Slice(bySpend)))
	top := int(math.Ceil(float64(n) / 5))
	var topSpent float64
	for _, v := range bySpend[:top] {
		topSpent += math.Max(0, v)
	}

	summary.Customers = n
	summary.RepeatRate = roundHundredths(float64(summary.Repeat) / float64(n) * 100)
	if totalOrders > 0 {
		summary.AverageOrder = amount(summary.Spent / float64(totalOrders))
	}
	if totalTakings > 0 {
		summary.TopFifthShare = roundHundredths(topSpent / totalTakings * 100)
	}
	if len(gaps) > 0 {
		summary.TypicalGapDays = roundHundredths(medianOf(gaps))
	}
	for _, name := range ValueSegments {
		seg := bySegment[name]
		if seg == nil {
			seg = &SegmentSummary{Segment: name}
		}
		if totalTakings > 0 {
			seg.Share = roundHundredths(takings[name] / totalTakings * 100)
		}
		seg.Spent = amount(seg.Spent)
		summary.Segments = append(summary.Segments, *seg)
	}
	summary.Spent = amount(summary.Spent)
	summary.AtRiskSpent = amount(summary.AtRiskSpent)

	rank := make(map[string]int, len(ValueSegments))
	for i, name := range ValueSegments {
		rank[name] = i
	}
	sort.SliceStable(scores, func(i, j int) bool {
		a, b := scores[i], scores[j]
		if rank[a.Segment] != rank[b.Segment] {
			return rank[a.Segment] < rank[b.Segment]
		}
		if a.Spent != b.Spent {
			return a.Spent > b.Spent
		}
		return a.CustomerID < b.CustomerID
	})
	return scores, summary
}

// WinBack orders the customers worth calling: those whose next purchase is
// late by their own rhythm, the ones who spent the most first. limit caps the
// list (0: all of them).
func WinBack(scores []CustomerScore, limit int) []CustomerScore {
	out := make([]CustomerScore, 0)
	for _, s := range scores {
		if s.ChurnRisk != RiskLow {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Spent != out[j].Spent {
			return out[i].Spent > out[j].Spent
		}
		return out[i].OverdueRatio > out[j].OverdueRatio
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
