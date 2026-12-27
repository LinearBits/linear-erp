package service

import (
	"reflect"
	"testing"
	"time"
)

func isoDate(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

var insightsToday = isoDate("2026-12-01")

func bought(id string, orders int, spent float64, first, last string) Purchases {
	return Purchases{CustomerID: id, Orders: orders, Spent: spent, First: isoDate(first), Last: isoDate(last)}
}

func scoreOf(t *testing.T, scores []CustomerScore, id string) CustomerScore {
	t.Helper()
	for _, s := range scores {
		if s.CustomerID == id {
			return s
		}
	}
	t.Fatalf("no score for %q", id)
	return CustomerScore{}
}

func TestFifths(t *testing.T) {
	cases := []struct {
		name   string
		values []float64
		higher bool
		want   []int
	}{
		{"ten values, one per rank", []float64{10, 9, 8, 7, 6, 5, 4, 3, 2, 1}, true, []int{5, 5, 4, 4, 3, 3, 2, 2, 1, 1}},
		{"lower is better", []float64{1, 2, 3, 4, 5}, false, []int{5, 4, 3, 2, 1}},
		{"ties share the middle rank's score", []float64{7, 7, 7, 1, 1}, true, []int{4, 4, 4, 2, 2}},
		{"a large tie takes the middle of its ranks, not the top", []float64{9, 4, 1, 1, 1, 1, 1, 1, 1, 1}, true, []int{5, 5, 3, 3, 3, 3, 3, 3, 3, 3}},
		{"one value is the best fifth", []float64{42}, true, []int{5}},
		{"all equal", []float64{3, 3, 3, 3, 3}, true, []int{3, 3, 3, 3, 3}},
		{"none", nil, true, []int{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fifths(tc.values, tc.higher); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("fifths = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSegmentOf(t *testing.T) {
	cases := []struct {
		r, f, m, orders int
		risk            string
		want            string
	}{
		{5, 5, 5, 12, RiskLow, SegmentChampions},
		{4, 4, 4, 6, RiskLow, SegmentChampions},
		{5, 1, 1, 1, RiskLow, SegmentNew},
		{5, 1, 5, 1, RiskLow, SegmentNew},       // one large first order
		{5, 5, 2, 9, RiskLow, SegmentLoyal},     // often, small baskets
		{3, 2, 5, 3, RiskLow, SegmentLoyal},     // big spender, a while ago
		{4, 2, 2, 2, RiskLow, SegmentPromising}, // lately, little so far
		{3, 3, 3, 4, RiskLow, SegmentNeedsAttention},
		{3, 1, 1, 1, RiskLow, SegmentNeedsAttention},
		{2, 5, 5, 9, RiskLow, SegmentAtRisk},
		{1, 3, 2, 4, RiskLow, SegmentAtRisk},
		{2, 2, 2, 2, RiskLow, SegmentLost},
		{1, 1, 1, 1, RiskLow, SegmentLost},
		// Ranked near the top of a quiet base, but long overdue by their own
		// rhythm: no longer a good customer.
		{4, 4, 4, 6, RiskHigh, SegmentAtRisk},
		{5, 1, 1, 1, RiskHigh, SegmentLost},
		{2, 5, 5, 9, RiskHigh, SegmentAtRisk},
		// Late, not gone: the good segments want attention.
		{5, 5, 5, 12, RiskMedium, SegmentNeedsAttention},
		{5, 5, 2, 9, RiskMedium, SegmentNeedsAttention},
		{5, 1, 1, 1, RiskMedium, SegmentNeedsAttention},
		{4, 2, 2, 2, RiskMedium, SegmentNeedsAttention},
		{2, 5, 5, 9, RiskMedium, SegmentAtRisk},
		{1, 1, 1, 1, RiskMedium, SegmentLost},
	}
	for _, tc := range cases {
		if got := segmentOf(tc.r, tc.f, tc.m, tc.orders, tc.risk); got != tc.want {
			t.Errorf("segmentOf(R%d F%d M%d, %d orders, %s risk) = %s, want %s", tc.r, tc.f, tc.m, tc.orders, tc.risk, got, tc.want)
		}
	}
}

func TestScoreCustomers(t *testing.T) {
	purchases := []Purchases{
		// Buys every month, last week: the best on all three.
		bought("champion", 12, 6000, "2025-12-20", "2026-11-25"),
		// Bought monthly and a lot, then stopped four months ago.
		bought("slipping", 6, 3000, "2026-02-01", "2026-07-30"),
		// One order, ten days ago.
		bought("newcomer", 1, 150, "2026-11-21", "2026-11-21"),
		// One small order, eleven months ago.
		bought("gone", 1, 40, "2026-01-05", "2026-01-05"),
		// Every other month, on time.
		bought("steady", 5, 900, "2026-02-10", "2026-10-15"),
		// Not counted.
		{CustomerID: "", Orders: 3, Spent: 99, First: isoDate("2026-05-01"), Last: isoDate("2026-06-01")},
		{CustomerID: "refunded-all", Orders: 0, Spent: 0},
	}
	scores, summary := ScoreCustomers(purchases, insightsToday, 365, 2)
	if len(scores) != 5 || summary.Customers != 5 {
		t.Fatalf("scored %d customers (summary %d), want 5", len(scores), summary.Customers)
	}

	champion := scoreOf(t, scores, "champion")
	if champion.Segment != SegmentChampions || champion.Recency != 5 || champion.Frequency != 5 || champion.Monetary != 5 ||
		champion.RecencyDays != 6 || champion.AverageOrder != 500 || champion.ChurnRisk != RiskLow {
		t.Fatalf("champion = %+v", champion)
	}
	// 340 days over 11 gaps is every 30.91 days; with the typical 35.8 counted
	// twice that is (340 + 71.6) / 13.
	if champion.UsualGapDays != 31.66 || champion.ExpectedNext != "2026-12-27" || champion.OverdueRatio != 0.19 {
		t.Fatalf("champion rhythm = every %v days, next %s, ratio %v", champion.UsualGapDays, champion.ExpectedNext, champion.OverdueRatio)
	}

	// 179 days over 5 gaps is every 35.8 days; 124 days since is 3.46 times that.
	slipping := scoreOf(t, scores, "slipping")
	if slipping.Segment != SegmentAtRisk || slipping.ChurnRisk != RiskHigh || slipping.RecencyDays != 124 ||
		slipping.UsualGapDays != 35.8 || slipping.OverdueRatio != 3.46 || slipping.ExpectedNext != "2026-09-04" {
		t.Fatalf("slipping = %+v", slipping)
	}

	// The repeat customers' gaps are 30.91, 35.8 and 61.75 days: a one-order
	// customer is held to the middle one.
	if summary.TypicalGapDays != 35.8 {
		t.Fatalf("typical gap = %v, want 35.8", summary.TypicalGapDays)
	}
	newcomer := scoreOf(t, scores, "newcomer")
	if newcomer.Segment != SegmentNew || newcomer.UsualGapDays != 35.8 || newcomer.ChurnRisk != RiskLow || newcomer.FirstOrder != "2026-11-21" {
		t.Fatalf("newcomer = %+v", newcomer)
	}
	gone := scoreOf(t, scores, "gone")
	if gone.Segment != SegmentLost || gone.ChurnRisk != RiskHigh || gone.RecencyDays != 330 {
		t.Fatalf("gone = %+v", gone)
	}
	// 247 days over 4 gaps is every 61.75 days, pulled toward the typical 35.8:
	// (247 + 71.6) / 6. 47 days since is on time.
	steady := scoreOf(t, scores, "steady")
	if steady.UsualGapDays != 53.1 || steady.ChurnRisk != RiskLow || steady.Segment != SegmentNeedsAttention {
		t.Fatalf("steady = %+v", steady)
	}

	if summary.Spent != 10090 || summary.Repeat != 3 || summary.RepeatRate != 60 || summary.AverageOrder != 403.6 {
		t.Fatalf("summary = %+v", summary)
	}
	// The best-spending fifth of five customers is one: 6000 of 10090.
	if summary.TopFifthShare != 59.46 {
		t.Fatalf("top fifth share = %v, want 59.46", summary.TopFifthShare)
	}
	if summary.AtRiskCustomers != 2 || summary.AtRiskSpent != 3040 {
		t.Fatalf("at risk = %d customers, %v spent; want the two who stopped (3040)", summary.AtRiskCustomers, summary.AtRiskSpent)
	}
	// Every segment is listed, best first, with its share of the takings.
	if len(summary.Segments) != len(ValueSegments) || summary.Segments[0].Segment != SegmentChampions ||
		summary.Segments[0].Customers != 1 || summary.Segments[0].Share != 59.46 {
		t.Fatalf("segments = %+v", summary.Segments)
	}
	var share float64
	for _, s := range summary.Segments {
		share += s.Share
	}
	if share < 99.9 || share > 100.1 {
		t.Fatalf("segment shares sum to %v, want 100", share)
	}

	// Best customers first: by segment, then by spend.
	order := make([]string, len(scores))
	for i, s := range scores {
		order[i] = s.CustomerID
	}
	want := []string{"champion", "newcomer", "steady", "slipping", "gone"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

// Most customers of a shop buy once. Ranked against each other they tie, and
// a tie must not score them as frequent buyers.
func TestScoreCustomersOneTimeBuyersAreNotFrequent(t *testing.T) {
	purchases := []Purchases{
		bought("regular", 9, 900, "2026-03-01", "2026-11-20"),
		bought("returning", 3, 300, "2026-08-01", "2026-11-10"),
	}
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		purchases = append(purchases, bought("once-"+id, 1, 60, "2026-05-10", "2026-05-10"))
	}
	scores, _ := ScoreCustomers(purchases, insightsToday, 365, 2)
	for _, score := range scores {
		if score.Orders == 1 && (score.Frequency != 1 || score.Segment == SegmentLoyal || score.Segment == SegmentChampions) {
			t.Fatalf("%s bought once: frequency %d, segment %s", score.CustomerID, score.Frequency, score.Segment)
		}
	}
	if regular := scoreOf(t, scores, "regular"); regular.Frequency != 5 {
		t.Fatalf("regular = %+v", regular)
	}
}

// Two orders a day apart are not a daily habit: a week later the customer is
// not three times overdue.
func TestScoreCustomersTwoClosePurchasesAreNotARhythm(t *testing.T) {
	purchases := []Purchases{
		bought("twice", 2, 200, "2026-11-22", "2026-11-23"),
		bought("monthly-a", 6, 600, "2026-06-01", "2026-11-01"),
		bought("monthly-b", 5, 500, "2026-07-05", "2026-11-05"),
		bought("monthly-c", 7, 700, "2026-05-10", "2026-11-10"),
	}
	scores, summary := ScoreCustomers(purchases, insightsToday, 365, 2)
	twice := scoreOf(t, scores, "twice")
	// The gaps are 1, 30.6, 30.67 and 30.75 days: the typical one is 30.63,
	// and one gap of a day is blended with two of those.
	if summary.TypicalGapDays != 30.63 || twice.UsualGapDays != 20.76 {
		t.Fatalf("typical gap %v, usual gap %v; want 30.63 and (1 + 61.27) / 3 = 20.76", summary.TypicalGapDays, twice.UsualGapDays)
	}
	if twice.ChurnRisk != RiskLow || twice.RecencyDays != 8 {
		t.Fatalf("eight days after two close purchases = %+v, want low risk", twice)
	}
}

// A customer refunded more than they paid is not a negative share of the
// takings, and does not push another segment's share past all of it.
func TestScoreCustomersSharesIgnoreNetRefunds(t *testing.T) {
	scores, summary := ScoreCustomers([]Purchases{
		bought("buyer", 4, 800, "2026-08-01", "2026-11-20"),
		bought("other", 2, 200, "2026-09-01", "2026-11-01"),
		bought("refunded", 1, -600, "2026-10-01", "2026-10-01"),
	}, insightsToday, 365, 2)
	if len(scores) != 3 || summary.Spent != 400 {
		t.Fatalf("scored %d, spent %v", len(scores), summary.Spent)
	}
	// The best-spending fifth is one customer: 800 of the 1,000 that came in.
	if summary.TopFifthShare != 80 {
		t.Fatalf("top fifth share = %v, want 80", summary.TopFifthShare)
	}
	var total float64
	for _, seg := range summary.Segments {
		if seg.Share < 0 || seg.Share > 100 {
			t.Fatalf("segment %s holds %v%% of the takings", seg.Segment, seg.Share)
		}
		total += seg.Share
	}
	if total < 99.9 || total > 100.1 {
		t.Fatalf("segment shares sum to %v, want 100", total)
	}
}

func TestScoreCustomersWithoutRepeatBuyers(t *testing.T) {
	// Nobody bought twice: the window's length stands in for the usual gap.
	scores, summary := ScoreCustomers([]Purchases{
		bought("a", 1, 100, "2026-11-01", "2026-11-01"),
		bought("b", 1, 50, "2026-03-01", "2026-03-01"),
	}, insightsToday, 90, 2)
	if summary.TypicalGapDays != 0 || summary.Repeat != 0 || summary.RepeatRate != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	if a := scoreOf(t, scores, "a"); a.UsualGapDays != 90 || a.ChurnRisk != RiskLow {
		t.Fatalf("a = %+v", a)
	}
	// 275 days against 90 is three times over: gone.
	if b := scoreOf(t, scores, "b"); b.ChurnRisk != RiskHigh || b.OverdueRatio != 3.06 {
		t.Fatalf("b = %+v", b)
	}

	empty, none := ScoreCustomers(nil, insightsToday, 365, 2)
	if len(empty) != 0 || empty == nil || none.Customers != 0 || len(none.Segments) != len(ValueSegments) {
		t.Fatalf("empty = %v, %+v", empty, none)
	}
}

func TestWinBack(t *testing.T) {
	scores := []CustomerScore{
		{CustomerID: "fine", Spent: 9000, ChurnRisk: RiskLow},
		{CustomerID: "small-late", Spent: 100, ChurnRisk: RiskHigh, OverdueRatio: 5},
		{CustomerID: "big-late", Spent: 4000, ChurnRisk: RiskMedium, OverdueRatio: 1.6},
		{CustomerID: "big-later", Spent: 4000, ChurnRisk: RiskHigh, OverdueRatio: 4},
	}
	got := WinBack(scores, 0)
	ids := make([]string, len(got))
	for i, s := range got {
		ids[i] = s.CustomerID
	}
	// The most valuable first; between equals, the more overdue.
	if !reflect.DeepEqual(ids, []string{"big-later", "big-late", "small-late"}) {
		t.Fatalf("win back = %v", ids)
	}
	if capped := WinBack(scores, 2); len(capped) != 2 || capped[1].CustomerID != "big-late" {
		t.Fatalf("capped = %+v", capped)
	}
	if none := WinBack(scores[:1], 5); none == nil || len(none) != 0 {
		t.Fatalf("nobody at risk = %v", none)
	}
}

func TestScoreCustomers_KeepsTheCurrencysThirdDecimal(t *testing.T) {
	day := isoDate("2026-11-20")
	scores, summary := ScoreCustomers([]Purchases{{CustomerID: "a", Orders: 2, Spent: 12.345, First: day, Last: day}}, isoDate("2026-12-01"), 365, 3)
	if scores[0].Spent != 12.345 || scores[0].AverageOrder != 6.173 || summary.Spent != 12.345 {
		t.Fatalf("a Kuwaiti shop reads %+v, %+v", scores[0], summary)
	}
}
