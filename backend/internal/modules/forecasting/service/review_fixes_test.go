package service

import (
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A product that sells 12 every fourth period sells 3 a period. Seeding the
// gap with 1 (as if it sold every period) forecast several times that.
func TestCrostonDoesNotStartAsIfItSoldEveryPeriod(t *testing.T) {
	history := []float64{12, 0, 0, 0, 12, 0, 0, 0, 12, 0, 0, 0}
	fit := fitCroston(history, 0.1)
	if got, want := fit.ahead(1), 0.95*12/4; !near(got, want, 1e-9) {
		t.Fatalf("forecast = %v, want %v", got, want)
	}
	if fit.warmup != 5 {
		t.Fatalf("warmup = %d, want 5", fit.warmup)
	}
	for period := 5; period < len(history); period++ {
		if !near(fit.fitted[period], 0.95*3, 1e-9) {
			t.Fatalf("fitted[%d] = %v, want %v", period, fit.fitted[period], 0.95*3)
		}
	}
	// One sale in six periods is all that is known: 12 over the 6 periods.
	once := fitCroston([]float64{0, 0, 12, 0, 0, 0, 0, 0}, 0.2)
	if got, want := once.ahead(3), 0.9*12/6; !near(got, want, 1e-9) {
		t.Fatalf("one demand: forecast = %v, want %v", got, want)
	}
	if once.warmup != 8 {
		t.Fatalf("one demand: warmup = %d, want no fitted forecast at all", once.warmup)
	}
	// A first sale in the latest period is one sale in twelve periods, not a
	// sale every period from now on.
	fresh := fitCroston([]float64{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 12}, 0.1)
	if got, want := fresh.ahead(1), 0.95*12/12; !near(got, want, 1e-9) {
		t.Fatalf("one sale, just now: forecast = %v, want %v", got, want)
	}
}

func TestAutoComparesEveryMethodOverTheSamePeriods(t *testing.T) {
	// 30 months with a yearly season: six periods can be held back after two
	// seasons, so the seasonal method is tried, and every other method is
	// replayed over those same six.
	history := series(30, func(t int) float64 { return 100 + 40*math.Sin(2*math.Pi*float64(t)/12) })
	proj, ok := Project(history, ForecastParams{ModelType: ModelAuto, Alpha: 0.3, SeasonLength: 12}, 3)
	if !ok {
		t.Fatal("no projection")
	}
	methods := map[string]bool{}
	for _, c := range proj.Candidates {
		methods[c.Method] = true
		if c.origins != 6 {
			t.Errorf("%s was replayed from %d origins, want the 6 every method shares", c.Method, c.origins)
		}
	}
	if !methods[ModelHoltWinters] || !methods[ModelExponentialSmoothing] {
		t.Fatalf("candidates = %v", methods)
	}

	// Exactly two seasons leave nothing to check a seasonal fit against, and
	// three periods past them would cut every method's replay from nine
	// periods to three: the seasonal method waits for more history.
	for _, n := range []int{24, 27} {
		short, _ := Project(history[:n], ForecastParams{ModelType: ModelAuto, Alpha: 0.3, SeasonLength: 12}, 3)
		for _, c := range short.Candidates {
			if c.Method == ModelHoltWinters {
				t.Fatalf("the seasonal method was a candidate on %d periods", n)
			}
			if n == 27 && c.origins != 9 {
				t.Fatalf("%s was replayed from %d origins on 27 periods, want 9", c.Method, c.origins)
			}
		}
	}
}

func TestAutoForecastsOccasionalDemandAsARate(t *testing.T) {
	// Sells 9 every fifth period and has been quiet for four.
	history := series(30, func(t int) float64 {
		if t%5 == 0 {
			return 9
		}
		return 0
	})
	proj, ok := Project(history, ForecastParams{ModelType: ModelAuto, Alpha: 0.3}, 3)
	if !ok {
		t.Fatal("no projection")
	}
	for _, c := range proj.Candidates {
		if c.Method != ModelCroston && c.Method != ModelExponentialSmoothing {
			t.Errorf("%s is a candidate: it reads a quiet stretch as no demand", c.Method)
		}
		if c.Method == ModelExponentialSmoothing && c.Params.Alpha > 0.3 {
			t.Errorf("smoothing was tuned to alpha %v: fast enough to forget the last sale", c.Params.Alpha)
		}
	}
	for i, p := range proj.Points {
		if p.Value < 1 || p.Value > 3 {
			t.Errorf("period %d forecast = %v, want near the 1.8 a period it sells", i+1, p.Value)
		}
	}
}

// Offsets read off two seasons reproduce those seasons: without a floor the
// range of a two-season model is a fraction of the noise in the demand.
func TestSeasonalRangeOnTwoSeasonsIsNotReadOffItsOwnFit(t *testing.T) {
	noise := []float64{6, -5, 4, -7, 5, -4, 7, -6, 5, -5, 6, -4, -6, 5, -4, 7, -5, 4, -7, 6, -5, 5, -6, 4}
	history := series(24, func(t int) float64 { return 100 + 30*math.Sin(2*math.Pi*float64(t)/12) + noise[t] })
	params := ForecastParams{ModelType: ModelHoltWinters, Alpha: 0.2, Beta: 0.1, Gamma: 0.1, SeasonLength: 12, Coverage: 80}
	proj, ok := Project(history, params, 2)
	if !ok {
		t.Fatal("no projection")
	}
	floor := seasonalNaiveError(history, 12)
	if floor < 5 {
		t.Fatalf("the season-before error is %v: the test series is not noisy", floor)
	}
	if proj.Sigma < round4(floor) {
		t.Fatalf("sigma = %v, want at least the %v of repeating the season before", proj.Sigma, floor)
	}
	if width := proj.Points[0].Upper - proj.Points[0].Lower; width < 2*floor {
		t.Fatalf("range width = %v, too narrow for noise of %v", width, floor)
	}
}

func TestTrackFlagsDriftAShortForecastCanShow(t *testing.T) {
	closed := func(predicted, lower, upper, actual float64) OutlookPeriod {
		return OutlookPeriod{Predicted: predicted, Lower: ptr(lower), Upper: ptr(upper), Actual: ptr(actual), Closed: true}
	}
	// Three periods, the default horizon: the signal cannot pass 4, but the
	// last two sold more than the top of their range.
	low := Track([]OutlookPeriod{closed(10, 6, 14, 13), closed(10, 6, 14, 19), closed(10, 6, 14, 18)})
	if low.Above != 2 || low.Below != 0 || low.WithinRange != 1 || !low.Drifting {
		t.Fatalf("under-forecasting = %+v, want drifting", low)
	}
	if low.Signal == nil || math.Abs(*low.Signal) >= DriftSignal {
		t.Fatalf("signal = %v: the test must not rely on it", low.Signal)
	}
	// The same two misses with a period inside the range since: not running.
	if eased := Track([]OutlookPeriod{closed(10, 6, 14, 19), closed(10, 6, 14, 18), closed(10, 6, 14, 13)}); eased.Drifting {
		t.Fatalf("back inside its range = %+v, want no drift", eased)
	}
	// A product that sells 10 every fifth period is forecast at 1.8 with a
	// range from 0: each sale beats the range, the quiet periods sit on its
	// floor, and the forecast is right.
	var occasional []OutlookPeriod
	for period := range 12 {
		sold := 0.0
		if period%5 == 4 {
			sold = 10
		}
		occasional = append(occasional, closed(1.8, 0, 6.76, sold))
	}
	if rare := Track(occasional); rare.Drifting || rare.Above != 2 {
		t.Fatalf("occasional demand = %+v, want two sales over the range and no drift", rare)
	}
	// One over and one under is noise, not drift.
	if mixed := Track([]OutlookPeriod{closed(10, 6, 14, 19), closed(10, 6, 14, 2), closed(10, 6, 14, 11)}); mixed.Drifting {
		t.Fatalf("misses to both sides = %+v, want no drift", mixed)
	}
	// One miss alone is not drift either.
	if once := Track([]OutlookPeriod{closed(10, 6, 14, 19), closed(10, 6, 14, 12)}); once.Drifting {
		t.Fatalf("one miss = %+v, want no drift", once)
	}
	// Five periods all a little high, inside their ranges: the signal says so.
	var high []OutlookPeriod
	for range 5 {
		high = append(high, closed(10, 6, 14, 8))
	}
	if steady := Track(high); !steady.Drifting || steady.Above+steady.Below != 0 {
		t.Fatalf("always high = %+v, want drifting by the signal", steady)
	}
	// Four periods a hair off the same way give a signal of exactly four,
	// as an unbiased forecast does one time in eight: not drift.
	if four := Track(high[:4]); four.Drifting || four.Signal == nil || *four.Signal != 4 {
		t.Fatalf("four small misses = %+v, want a signal of 4 and no drift", four)
	}
}

func TestPlanSaysWhenAnOpenOrderShouldBeHurried(t *testing.T) {
	// 3 on hand at one a day: out on day 4. A new order takes 5 days.
	in := steady(3)
	in.Receipts = []Receipt{{Quantity: 4, Due: date("2026-09-20")}}
	late := Plan(in)
	if late.Urgency != UrgencyOverdue || late.SuggestedQuantity <= 0 || !late.Expedite {
		t.Fatalf("late order = %s, order %v, expedite %t; want overdue, an order, and the open one hurried",
			late.Urgency, late.SuggestedQuantity, late.Expedite)
	}

	// With time to order before the dip there is no need to chase anyone.
	in = steady(10)
	in.Receipts = []Receipt{{Quantity: 4, Due: date("2026-09-25")}}
	if inTime := Plan(in); inTime.Urgency != UrgencyOrderNow || inTime.Expedite {
		t.Fatalf("order in time = %s, expedite %t; want order_now without expediting", inTime.Urgency, inTime.Expedite)
	}

	// Nothing on order: there is nothing to expedite, whatever the ceiling.
	in = steady(3)
	in.MaxStock = 3
	capped := Plan(in)
	if capped.Expedite || !capped.Capped || capped.SuggestedQuantity != 0 || capped.Urgency != UrgencyOverdue {
		t.Fatalf("ceiling at the stock held = %+v; want capped, nothing to order, nothing to expedite", capped)
	}
	in.MaxStock = 20
	if partly := Plan(in); !partly.Capped || partly.SuggestedQuantity != 17 {
		t.Fatalf("ceiling of 20 = order %v, capped %t; want 17 and capped", partly.SuggestedQuantity, partly.Capped)
	}
	if free := Plan(steady(3)); free.Capped || free.Expedite {
		t.Fatalf("no ceiling, nothing on order = %+v", free)
	}
}

func TestPlanCountsLateAndUndatedOrdersOnTrust(t *testing.T) {
	in := steady(2)
	in.Receipts = []Receipt{
		{Quantity: 5, Due: date("2026-08-20")},
		{Quantity: 7},
		{Quantity: 3, Due: date("2026-09-10")},
	}
	plan := Plan(in)
	if plan.OnOrder != 15 || plan.OverdueOnOrder != 5 || plan.UndatedOnOrder != 7 {
		t.Fatalf("on order %v, overdue %v, undated %v; want 15, 5, 7", plan.OnOrder, plan.OverdueOnOrder, plan.UndatedOnOrder)
	}
}

func TestPlanBoundsTheLeadTime(t *testing.T) {
	in := steady(5)
	in.LeadTimeDays = 4_000_000
	plan := Plan(in)
	if plan.Urgency != UrgencyOverdue {
		t.Fatalf("urgency = %s", plan.Urgency)
	}
	// One a day in September, 31/31 after: demand over the bounded lead time.
	if plan.ReorderPoint > float64(MaxLeadTimeDays+in.ReviewDays)+1 {
		t.Fatalf("reorder point = %v: the lead time was not bounded", plan.ReorderPoint)
	}
}

func TestReceiptShares(t *testing.T) {
	shares := receiptShares([]forecastRate{
		{modelID: "north", productID: "rice", warehouseID: "n", daily: 3},
		{modelID: "south", productID: "rice", warehouseID: "s", daily: 1},
		{modelID: "alone", productID: "oil", warehouseID: "n", daily: 5},
		{modelID: "east", productID: "salt", warehouseID: "e"},
		{modelID: "west", productID: "salt", warehouseID: "w"},
	})
	if shares["north"] != 0.75 || shares["south"] != 0.25 {
		t.Fatalf("rice shares = %v, want 0.75 and 0.25", shares)
	}
	if _, shared := shares["alone"]; shared {
		t.Fatalf("a product's only warehouse forecast shares with nobody: %v", shares)
	}
	if shares["east"] != 0.5 || shares["west"] != 0.5 {
		t.Fatalf("no demand forecast: shares = %v, want even", shares)
	}

	// Two forecasts of one warehouse plan the same stock: each counts all of
	// that warehouse's orders, not half.
	same := receiptShares([]forecastRate{
		{modelID: "weekly", productID: "rice", warehouseID: "n", daily: 2},
		{modelID: "monthly", productID: "rice", warehouseID: "n", daily: 4},
	})
	if len(same) != 0 {
		t.Fatalf("one warehouse, two forecasts: shares = %v, want every order counted by each", same)
	}
	// With a second warehouse the first one's two forecasts both carry its
	// share: 3 a day (the mean of 2 and 4) against the other's 1.
	mixed := receiptShares([]forecastRate{
		{modelID: "weekly", productID: "rice", warehouseID: "n", daily: 2},
		{modelID: "monthly", productID: "rice", warehouseID: "n", daily: 4},
		{modelID: "south", productID: "rice", warehouseID: "s", daily: 1},
	})
	if mixed["weekly"] != 0.75 || mixed["monthly"] != 0.75 || mixed["south"] != 0.25 {
		t.Fatalf("shares = %v, want 0.75 for both forecasts of the north and 0.25 for the south", mixed)
	}
}

// Two warehouses each forecast one a day. 10 are on order for the product:
// counted whole by both, each would look safe for another week and nothing
// would be bought.
func TestAssemblePlanCountsAnOpenOrderOnce(t *testing.T) {
	today := date("2026-09-01")
	sigma := 0.0
	models := []planModel{
		{id: "north", name: "Rice north", productID: "rice", warehouseID: "north", period: PeriodMonth, periods: steadyPeriods(), sigma: &sigma},
		{id: "south", name: "Rice south", productID: "rice", warehouseID: "south", period: PeriodMonth, periods: steadyPeriods(), sigma: &sigma},
		{id: "all", name: "Rice", productID: "rice", period: PeriodMonth, periods: steadyPeriods()},
	}
	stock := []stockRow{
		{productID: "rice", warehouseID: "north", onHand: 5},
		{productID: "rice", warehouseID: "south", onHand: 5},
	}
	receipts := []receiptRow{{productID: "rice", Receipt: Receipt{Quantity: 10, Due: date("2026-09-03")}}}
	facts := map[string]plugincaps.ProductSupplyFacts{"rice": {Name: "Rice", SupplierID: "v1", LeadTimeDays: 5, UnitCost: 2}}
	shares := receiptShares([]forecastRate{
		{modelID: "north", productID: "rice", warehouseID: "north", daily: 1},
		{modelID: "south", productID: "rice", warehouseID: "south", daily: 1},
	})

	byModel := map[string]ReplenishmentItem{}
	for _, item := range assemblePlan(models, stock, receipts, facts, shares, nil, planSettings{serviceLevel: 95, reviewDays: 7, cycleDays: 30}, today) {
		byModel[item.ModelID] = item
	}
	for _, id := range []string{"north", "south"} {
		item := byModel[id]
		if item.OnOrder != 5 || item.OnOrderShare != 0.5 || item.Position != 10 {
			t.Fatalf("%s counts %v on order (share %v), position %v; want half of the 10", id, item.OnOrder, item.OnOrderShare, item.Position)
		}
		// Out on day 10, so an order must go by day 5: 42 days of demand to
		// cover, 10 in hand and on the way.
		if item.Urgency != UrgencyOrderNow || item.SuggestedQuantity != 32 || item.SpreadUnknown {
			t.Fatalf("%s: %s, orders %v (spread unknown %t); want order_now 32", id, item.Urgency, item.SuggestedQuantity, item.SpreadUnknown)
		}
	}
	// The forecast for all warehouses sees all the stock and all the order,
	// and says its buffer could not be sized.
	if all := byModel["all"]; all.OnOrder != 10 || all.OnOrderShare != 1 || all.OnHand != 10 || !all.SpreadUnknown {
		t.Fatalf("all warehouses = %+v", all)
	}
}
