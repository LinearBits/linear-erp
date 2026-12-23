package service

import "testing"

var promiseToday = cd("2026-12-01")

func want(order, due string, quantity float64) PromiseDemand {
	d := PromiseDemand{OrderID: order, Quantity: quantity}
	if due != "" {
		d.Due = cd(due)
	}
	return d
}

func coming(day string, quantity float64) PromiseSupply {
	s := PromiseSupply{Quantity: quantity}
	if day != "" {
		s.Day = cd(day)
	}
	return s
}

func dayOf(t *testing.T, result PromiseResult, day string) PromiseDay {
	t.Helper()
	for _, row := range result.Timeline {
		if row.Day == day {
			return row
		}
	}
	t.Fatalf("no timeline row for %s in %+v", day, result.Timeline)
	return PromiseDay{}
}

func TestPromise_StockThatLaterOrdersNeedIsNotOfferedTwice(t *testing.T) {
	// 100 on the shelf, 10 set aside. 40 due on the 5th, 30 on the 12th; 50
	// arrive on the 10th.
	got := Promise(PromiseInput{
		Today: promiseToday, OnHand: 100, Reserved: 10,
		Demands:  []PromiseDemand{want("so-2", "2026-12-12", 30), want("so-1", "2026-12-05", 40)},
		Supplies: []PromiseSupply{coming("2026-12-10", 50)},
	})
	if got.Available != 90 || got.Committed != 70 || got.Incoming != 50 || got.Short != 0 || len(got.Shortfalls) != 0 {
		t.Fatalf("position = %+v", got)
	}
	// 90 today, but 40 goes on the 5th: only 50 can be promised for now.
	if got.PromisableNow != 50 {
		t.Fatalf("promisable now = %v, want 50", got.PromisableNow)
	}
	if row := dayOf(t, got, "2026-12-05"); row.Demand != 40 || row.Balance != 50 || row.Promisable != 50 {
		t.Fatalf("5 December = %+v", row)
	}
	// From the 10th the receipt is in: 100 on the shelf, 30 of it spoken for.
	if row := dayOf(t, got, "2026-12-10"); row.Receipts != 50 || row.Balance != 100 || row.Promisable != 70 {
		t.Fatalf("10 December = %+v", row)
	}
	if row := dayOf(t, got, "2026-12-12"); row.Balance != 70 || row.Promisable != 70 {
		t.Fatalf("12 December = %+v", row)
	}
	if len(got.Timeline) != 4 || got.Timeline[0].Day != "2026-12-01" {
		t.Fatalf("timeline = %+v", got.Timeline)
	}
}

func TestPromise_AnOrderThatFindsTooLittleWaitsItsTurn(t *testing.T) {
	// 10 on the shelf. 25 due on the 3rd, 10 on the 4th. 20 arrive on the
	// 8th and 30 on the 15th.
	got := Promise(PromiseInput{
		Today: promiseToday, OnHand: 10,
		Demands:  []PromiseDemand{want("first", "2026-12-03", 25), want("second", "2026-12-04", 10)},
		Supplies: []PromiseSupply{coming("2026-12-08", 20), coming("2026-12-15", 30)},
	})
	if len(got.Shortfalls) != 2 || got.Short != 25 || got.Unfilled != 0 {
		t.Fatalf("shortfalls = %+v, short %v, unfilled %v", got.Shortfalls, got.Short, got.Unfilled)
	}
	// The first takes the 10 and lacks 15: the 8th's receipt covers it.
	first := got.Shortfalls[0]
	if first.OrderID != "first" || first.Short != 15 || first.CoveredOn != "2026-12-08" || first.DaysLate != 5 {
		t.Fatalf("first = %+v", first)
	}
	// The second finds nothing and lacks all 10. After the first is covered
	// the 8th's receipt has 5 left for it; the rest comes on the 15th.
	second := got.Shortfalls[1]
	if second.OrderID != "second" || second.Short != 10 || second.CoveredOn != "2026-12-15" || second.DaysLate != 11 {
		t.Fatalf("second = %+v", second)
	}
	// Nothing can be promised until the backlog is cleared.
	if got.PromisableNow != 0 {
		t.Fatalf("promisable now = %v", got.PromisableNow)
	}
	if row := dayOf(t, got, "2026-12-08"); row.Balance != -5 || row.Promisable != 0 {
		t.Fatalf("8 December = %+v", row)
	}
	if row := dayOf(t, got, "2026-12-15"); row.Balance != 25 || row.Promisable != 25 {
		t.Fatalf("15 December = %+v", row)
	}
}

func TestPromise_NothingOnOrderLeavesAnOrderUnfilled(t *testing.T) {
	got := Promise(PromiseInput{
		Today: promiseToday, OnHand: 4,
		Demands: []PromiseDemand{want("so", "2026-12-06", 10)},
		// An overdue order and an undated one are not promised against.
		Supplies: []PromiseSupply{coming("2026-11-20", 50), coming("", 80), coming("2026-12-09", 0)},
	})
	if got.Incoming != 0 || got.OverdueIncoming != 50 || got.UndatedIncoming != 80 {
		t.Fatalf("supply = %+v", got)
	}
	if len(got.Shortfalls) != 1 || got.Shortfalls[0].Short != 6 || got.Shortfalls[0].CoveredOn != "" || got.Shortfalls[0].DaysLate != 0 {
		t.Fatalf("shortfall = %+v", got.Shortfalls)
	}
	if got.Unfilled != 6 || got.PromisableNow != 0 {
		t.Fatalf("unfilled %v, promisable %v", got.Unfilled, got.PromisableNow)
	}
}

func TestPromise_AnOrderPastItsDayOrWithoutOneIsWantedNow(t *testing.T) {
	got := Promise(PromiseInput{
		Today: promiseToday, OnHand: 30,
		Demands: []PromiseDemand{want("b-late", "2026-11-20", 12), want("a-undated", "", 8), want("zero", "2026-12-03", 0)},
	})
	today := dayOf(t, got, "2026-12-01")
	if today.Demand != 20 || today.Balance != 10 || got.PromisableNow != 10 || got.Committed != 20 || len(got.Timeline) != 1 {
		t.Fatalf("today = %+v, result %+v", today, got)
	}

	// Among orders due the same day the one entered first is served first.
	tight := Promise(PromiseInput{
		Today: promiseToday, OnHand: 15,
		Demands: []PromiseDemand{want("b", "2026-12-02", 10), want("a", "2026-12-02", 10)},
	})
	if len(tight.Shortfalls) != 1 || tight.Shortfalls[0].OrderID != "b" || tight.Shortfalls[0].Short != 5 {
		t.Fatalf("tie = %+v", tight.Shortfalls)
	}
}

func TestPromise_ReceiptsOnTheDayAnOrderIsDueArriveFirst(t *testing.T) {
	got := Promise(PromiseInput{
		Today: promiseToday, OnHand: 0,
		Demands:  []PromiseDemand{want("so", "2026-12-04", 10)},
		Supplies: []PromiseSupply{coming("2026-12-04", 10)},
	})
	if len(got.Shortfalls) != 0 || got.PromisableNow != 0 || dayOf(t, got, "2026-12-04").Balance != 0 {
		t.Fatalf("same-day receipt = %+v", got)
	}
	// More is reserved than is on the shelf: nothing to promise, no panic.
	over := Promise(PromiseInput{Today: promiseToday, OnHand: 5, Reserved: 9})
	if over.Available != -4 || over.PromisableNow != 0 || len(over.Timeline) != 1 || over.Shortfalls == nil {
		t.Fatalf("over-reserved = %+v", over)
	}
	// What arrives then makes up what was set aside before it fills an order.
	owing := Promise(PromiseInput{
		Today: promiseToday, OnHand: 5, Reserved: 9,
		Demands:  []PromiseDemand{want("so", "2026-12-02", 10)},
		Supplies: []PromiseSupply{coming("2026-12-05", 12), coming("2026-12-09", 6)},
	})
	if len(owing.Shortfalls) != 1 || owing.Shortfalls[0].CoveredOn != "2026-12-09" || owing.Unfilled != 0 {
		t.Fatalf("over-reserved with an order = %+v", owing)
	}
}

func TestPromise_StockAnOrderHoldsFillsThatOrder(t *testing.T) {
	// 10 on the shelf, all of it held by the one confirmed order for 10: the
	// hold is the order's own, so nothing is taken off for it (Reserved 0).
	full := Promise(PromiseInput{Today: promiseToday, OnHand: 10, Demands: []PromiseDemand{want("so", "2026-12-04", 10)}})
	if full.Available != 10 || full.Short != 0 || len(full.Shortfalls) != 0 || full.PromisableNow != 0 {
		t.Fatalf("a fully covered order = %+v", full)
	}
	// 10 on the shelf, 3 in a till cart, an order for 12: 5 short.
	part := Promise(PromiseInput{Today: promiseToday, OnHand: 10, Reserved: 3, Demands: []PromiseDemand{want("so", "2026-12-04", 12)}})
	if part.Available != 7 || part.Short != 5 || part.Unfilled != 5 {
		t.Fatalf("a partly held order = %+v", part)
	}
}
