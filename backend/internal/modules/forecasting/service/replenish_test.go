package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// One unit a day: 30 in September, 31 in October.
func steadyPeriods() []PlanPeriod {
	return []PlanPeriod{
		{Start: date("2026-09-01"), End: date("2026-09-30"), Demand: 30},
		{Start: date("2026-10-01"), End: date("2026-10-31"), Demand: 31},
	}
}

func steady(onHand float64) PlanInput {
	return PlanInput{
		Today: date("2026-09-01"), OnHand: onHand, Periods: steadyPeriods(),
		LeadTimeDays: 5, ReviewDays: 7, CycleDays: 30, ServiceLevel: 95,
	}
}

func sameDay(t *testing.T, name string, got *time.Time, want string) {
	t.Helper()
	if want == "" {
		if got != nil {
			t.Fatalf("%s = %s, want none", name, got.Format(dayLayout))
		}
		return
	}
	if got == nil || got.Format(dayLayout) != want {
		t.Fatalf("%s = %v, want %s", name, got, want)
	}
}

func TestServiceFactor(t *testing.T) {
	for level, want := range map[float64]float64{50: 0, 40: 0, 95: 1.6449, 97.5: 1.96, 99: 2.3263} {
		if got := serviceFactor(level); !near(got, want, 0.0005) {
			t.Errorf("serviceFactor(%v) = %v, want %v", level, got, want)
		}
	}
	if got := serviceFactor(100); got <= 3 || got > 4 {
		t.Errorf("serviceFactor(100) = %v, want a finite buffer near 3.7", got)
	}
}

func TestPlanOrdersBeforeTheNextReviewIsTooLate(t *testing.T) {
	got := Plan(steady(10))
	// 12 days are protected (5 to arrive + 7 to the next review) at 1 a day.
	if got.DailyDemand != 1 || got.SafetyStock != 0 || got.ReorderPoint != 12 || got.OrderUpTo != 42 {
		t.Fatalf("levels = %+v", got)
	}
	// Ten units serve ten days: the eleventh (index 10) runs out.
	sameDay(t, "stockout", got.Stockout, "2026-09-11")
	sameDay(t, "buffer breach", got.BufferBreach, "2026-09-11")
	sameDay(t, "order by", got.OrderBy, "2026-09-06")
	if got.CoverDays == nil || *got.CoverDays != 10 {
		t.Fatalf("cover = %v, want 10 days", got.CoverDays)
	}
	if got.Urgency != UrgencyOrderNow || got.SuggestedQuantity != 32 || got.Expedite {
		t.Fatalf("action = %s %v expedite %v, want order_now 32", got.Urgency, got.SuggestedQuantity, got.Expedite)
	}
}

func TestPlanBufferFollowsTheForecastError(t *testing.T) {
	in := steady(10)
	in.Sigma = 6
	got := Plan(in)
	// 1.6449 × 6 × √(12 protected days / 30.5 days per period).
	if !near(got.SafetyStock, 6.1905, 0.001) || !near(got.ReorderPoint, 18.1905, 0.001) {
		t.Fatalf("safety stock = %v, reorder point = %v", got.SafetyStock, got.ReorderPoint)
	}
	// The buffer is breached at the end of the fourth day, with 6 units still
	// on the shelf; an order takes 5 days, so the day to place it has passed.
	sameDay(t, "buffer breach", got.BufferBreach, "2026-09-04")
	sameDay(t, "stockout", got.Stockout, "2026-09-11")
	sameDay(t, "order by", got.OrderBy, "2026-08-30")
	if got.Urgency != UrgencyOverdue || got.SuggestedQuantity != 39 {
		t.Fatalf("action = %s %v, want overdue 39 (42 + 6.19 buffer − 10, rounded up)", got.Urgency, got.SuggestedQuantity)
	}
	in.ServiceLevel = 50
	if got := Plan(in); got.SafetyStock != 0 {
		t.Fatalf("a 50%% service level holds no buffer, got %v", got.SafetyStock)
	}
}

func TestPlanCountsOpenOrdersWhenTheyArrive(t *testing.T) {
	t.Run("arriving in time covers the plan", func(t *testing.T) {
		in := steady(10)
		in.Receipts = []Receipt{{Quantity: 100, Due: date("2026-09-04")}}
		got := Plan(in)
		if got.Urgency != UrgencyCovered || got.SuggestedQuantity != 0 || got.BufferBreach != nil || got.CoverDays != nil {
			t.Fatalf("plan = %+v, want covered", got)
		}
		if got.OnOrder != 100 || got.Position != 110 {
			t.Fatalf("on order = %v, position = %v", got.OnOrder, got.Position)
		}
	})
	t.Run("arriving too late asks to expedite, not to order more", func(t *testing.T) {
		in := steady(5)
		in.Receipts = []Receipt{{Quantity: 100, Due: date("2026-09-21")}}
		got := Plan(in)
		sameDay(t, "stockout", got.Stockout, "2026-09-06")
		if got.Urgency != UrgencyOrderNow || !got.Expedite || got.SuggestedQuantity != 0 {
			t.Fatalf("action = %s expedite %v qty %v, want order_now, expedite, nothing more to order",
				got.Urgency, got.Expedite, got.SuggestedQuantity)
		}
	})
	t.Run("an order without a date arrives after the lead time; a late one counts today", func(t *testing.T) {
		in := steady(3)
		in.Receipts = []Receipt{{Quantity: 4}, {Quantity: 2, Due: date("2026-08-20")}, {Quantity: -5}}
		got := Plan(in)
		// 3 + 2 today serve five days; 4 more arrive on day 5 and serve four.
		sameDay(t, "stockout", got.Stockout, "2026-09-10")
		if got.OnOrder != 6 {
			t.Fatalf("on order = %v, want 6 (a negative line is ignored)", got.OnOrder)
		}
	})
}

func TestPlanUrgency(t *testing.T) {
	cases := []struct {
		name    string
		onHand  float64
		lead    int
		urgency string
		qty     float64
	}{
		// Breach on day 2; an order takes 10 days: already too late for the buffer.
		{"overdue", 2, 10, UrgencyOverdue, 45},
		// Breach on day 12, order by day 7 = exactly the next review.
		{"order now at the next review", 12, 5, UrgencyOrderNow, 30},
		// Breach on day 13, order by day 8: the next review is still in time.
		{"soon", 13, 5, UrgencySoon, 0},
		// Breach on day 20, order by day 15: beyond two reviews.
		{"covered", 20, 5, UrgencyCovered, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := steady(tc.onHand)
			in.LeadTimeDays = tc.lead
			got := Plan(in)
			if got.Urgency != tc.urgency || got.SuggestedQuantity != tc.qty {
				t.Fatalf("urgency = %s, quantity = %v; want %s, %v", got.Urgency, got.SuggestedQuantity, tc.urgency, tc.qty)
			}
		})
	}
}

func TestPlanOrderSizeLimits(t *testing.T) {
	in := steady(10)
	in.MinOrder = 50
	if got := Plan(in); got.SuggestedQuantity != 50 {
		t.Fatalf("quantity = %v, want the minimum order of 50", got.SuggestedQuantity)
	}
	in.MaxStock = 40
	got := Plan(in)
	if got.OrderUpTo != 40 || got.SuggestedQuantity != 30 {
		t.Fatalf("order up to %v, quantity %v; want 40 and 30 (never past the most to hold)", got.OrderUpTo, got.SuggestedQuantity)
	}
	in = steady(10.5)
	in.Reserved = 0.2
	if got := Plan(in); got.Available != 10.3 || got.SuggestedQuantity != 32 {
		t.Fatalf("available = %v, quantity = %v; want 10.3 and 32 (whole units, rounded up)", got.Available, got.SuggestedQuantity)
	}
}

func TestPlanWithoutForecastDemandIsCovered(t *testing.T) {
	in := steady(0)
	in.Sigma = 5
	in.Periods = []PlanPeriod{{Start: date("2026-09-01"), End: date("2026-09-30"), Demand: 0}}
	got := Plan(in)
	if got.Urgency != UrgencyCovered || got.SuggestedQuantity != 0 || got.OrderBy != nil {
		t.Fatalf("plan = %+v, want nothing to do without demand", got)
	}
	if got := Plan(PlanInput{Today: date("2026-09-01")}); got.Urgency != UrgencyCovered || len(got.Projection) != 0 {
		t.Fatalf("empty plan = %+v", got)
	}
}

func TestPlanProjectsEachForecastPeriod(t *testing.T) {
	in := steady(40)
	in.Today = date("2026-09-11")
	in.Receipts = []Receipt{{Quantity: 25, Due: date("2026-10-03")}}
	got := Plan(in)
	if len(got.Projection) != 2 {
		t.Fatalf("projection = %+v, want September and October", got.Projection)
	}
	sep, oct := got.Projection[0], got.Projection[1]
	// 20 days of September remain: 40 − 20.
	if sep.Opening != 40 || sep.Demand != 20 || sep.Receipts != 0 || sep.Closing != 20 {
		t.Fatalf("September = %+v", sep)
	}
	if oct.Opening != 20 || oct.Demand != 31 || oct.Receipts != 25 || oct.Closing != 14 {
		t.Fatalf("October = %+v", oct)
	}
	if sep.Start != date("2026-09-01") || oct.End != date("2026-10-31") {
		t.Fatalf("periods = %s..%s", sep.Start, oct.End)
	}
}

func TestDemandRateOutsideTheForecast(t *testing.T) {
	periods := []PlanPeriod{
		{Start: date("2026-09-01"), End: date("2026-09-30"), Demand: 60},
		{Start: date("2026-10-01"), End: date("2026-10-31"), Demand: 31},
	}
	for day, want := range map[string]float64{
		"2026-08-15": 2, // before the forecast: the first period's rate
		"2026-09-30": 2,
		"2026-10-01": 1,
		"2026-12-25": 1, // after it: the last period's rate
	} {
		if got := demandRate(periods, date(day)); got != want {
			t.Errorf("rate on %s = %v, want %v", day, got, want)
		}
	}
	if demandRate(nil, date("2026-09-01")) != 0 {
		t.Error("no forecast: no demand")
	}
}

// The company's own reorder rule comes before the forecast for what it holds
// back and for what is at or below its level; the rest follows the forecast.
func TestPlanFollowsTheReorderRule(t *testing.T) {
	onOrder := func(in PlanInput, quantity float64) PlanInput {
		in.Receipts = []Receipt{{Quantity: quantity, Due: date("2026-09-02")}}
		return in
	}
	capped := steady(60)
	capped.MaxStock = 80
	for name, tc := range map[string]struct {
		in       PlanInput
		rule     plugincaps.ReorderAdvice
		urgency  string
		quantity float64
		orderBy  string
	}{
		"no rule":                             {in: steady(10), urgency: UrgencyOrderNow, quantity: 32, orderBy: "2026-09-06"},
		"above the rule's level":              {in: steady(10), rule: plugincaps.ReorderAdvice{Level: 9, SuggestedQuantity: 5}, urgency: UrgencyOrderNow, quantity: 32, orderBy: "2026-09-06"},
		"held back":                           {in: steady(2), rule: plugincaps.ReorderAdvice{Level: 9, HeldBack: true}, urgency: UrgencyCovered},
		"what the rule suggests":              {in: steady(10), rule: plugincaps.ReorderAdvice{Level: 15, SuggestedQuantity: 12.5}, urgency: UrgencyOrderNow, quantity: 13, orderBy: "2026-09-06"},
		"less what is on order":               {in: onOrder(steady(60), 20), rule: plugincaps.ReorderAdvice{Level: 60, SuggestedQuantity: 50}, urgency: UrgencyOrderNow, quantity: 30, orderBy: "2026-09-01"},
		"enough on order":                     {in: onOrder(steady(60), 50), rule: plugincaps.ReorderAdvice{Level: 60, SuggestedQuantity: 50}, urgency: UrgencyCovered},
		"no quantity: up to the forecast's":   {in: steady(10), rule: plugincaps.ReorderAdvice{Level: 15}, urgency: UrgencyOrderNow, quantity: 32, orderBy: "2026-09-06"},
		"no quantity: up to the rule's level": {in: steady(60), rule: plugincaps.ReorderAdvice{Level: 100}, urgency: UrgencyOrderNow, quantity: 40, orderBy: "2026-09-01"},
		"no quantity: never past the most":    {in: capped, rule: plugincaps.ReorderAdvice{Level: 100}, urgency: UrgencyOrderNow, quantity: 20, orderBy: "2026-09-01"},
		"overdue stays overdue":               {in: steady(2), rule: plugincaps.ReorderAdvice{Level: 5, SuggestedQuantity: 6}, urgency: UrgencyOverdue, quantity: 6, orderBy: "2026-08-29"},
	} {
		tc.rule.Priority = "urgent"
		plan := Plan(tc.in)
		got := plan.follow(tc.rule, tc.in)
		if got.Urgency != tc.urgency || got.SuggestedQuantity != tc.quantity {
			t.Errorf("%s: %s %v, want %s %v", name, got.Urgency, got.SuggestedQuantity, tc.urgency, tc.quantity)
		}
		sameDay(t, name+": order by", got.OrderBy, tc.orderBy)
		low := !tc.rule.HeldBack && tc.rule.Level > 0 && tc.in.OnHand <= tc.rule.Level
		if got.HeldBack != tc.rule.HeldBack || (got.RuleLevel > 0) != low || (got.Priority == "urgent") != low {
			t.Errorf("%s: held back %v, rule level %v, priority %q", name, got.HeldBack, got.RuleLevel, got.Priority)
		}
	}
}
