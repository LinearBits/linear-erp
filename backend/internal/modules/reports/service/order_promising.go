package service

import (
	"math"
	"sort"
	"time"
)

// PromiseDemand is one open sales order line for a product. Days are midnight
// UTC of the company's calendar date; a zero Due is an order with no delivery
// day, which is wanted now.
type PromiseDemand struct {
	OrderID  string
	Due      time.Time
	Quantity float64
}

// PromiseSupply is a quantity still to come on a purchase order sent to its
// supplier. A zero Day is an order with no expected day.
type PromiseSupply struct {
	Day      time.Time
	Quantity float64
}

// PromiseInput is what is known about one product on the day of asking.
type PromiseInput struct {
	Today time.Time
	// OnHand is the stock held and Reserved the part of it set aside for
	// anything but the open orders: what a confirmed order holds is its own,
	// and Demands already asks for it.
	OnHand, Reserved float64
	Demands          []PromiseDemand
	Supplies         []PromiseSupply
}

// PromiseDay is one day on which the product's position changes. A day
// between two of them stands as the earlier one does.
type PromiseDay struct {
	Day string `json:"day"`
	// Receipts arrive and Demand is due on the day; Balance is what is left
	// after both (negative: orders waiting for stock).
	Receipts float64 `json:"receipts"`
	Demand   float64 `json:"demand"`
	Balance  float64 `json:"balance"`
	// Promisable is what a new order for delivery on this day could be given
	// without taking stock from an order already promised: the lowest balance
	// from this day on, never below zero.
	Promisable float64 `json:"promisable"`
}

// PromiseShortfall is an open order line that cannot be filled on its day.
// Number and CustomerName are the order's, filled in by the report.
type PromiseShortfall struct {
	OrderID      string `json:"order_id"`
	Number       string `json:"number"`
	CustomerName string `json:"customer_name"`
	Due          string `json:"due"`
	// Quantity is what the line asks for and Short what stock cannot cover on
	// the day it is due.
	Quantity float64 `json:"quantity"`
	Short    float64 `json:"short"`
	// CoveredOn is the day a purchase order due by then covers the line in
	// full; empty when nothing on order does.
	CoveredOn string `json:"covered_on"`
	// DaysLate is how long after its day that is; 0 when CoveredOn is empty.
	DaysLate int `json:"days_late"`
}

// PromiseResult is one product's position against its open orders.
type PromiseResult struct {
	// Available is OnHand less Reserved; Committed what the open orders still
	// have to ship;
	// Incoming what dated purchase orders will bring from today on.
	Available float64 `json:"available"`
	Committed float64 `json:"committed"`
	Incoming  float64 `json:"incoming"`
	// OverdueIncoming is on purchase orders past their expected day and
	// UndatedIncoming on orders with none. Neither is promised against: the
	// supplier has given no day that still stands.
	OverdueIncoming float64 `json:"overdue_incoming"`
	UndatedIncoming float64 `json:"undated_incoming"`
	// PromisableNow is what a new order could be given today (see
	// PromiseDay.Promisable).
	PromisableNow float64 `json:"promisable_now"`
	// Short is the total quantity of open orders stock cannot cover on their
	// day, and Unfilled the part of it nothing on order covers either.
	Short    float64 `json:"short"`
	Unfilled float64 `json:"unfilled"`
	// Shortfalls are the lines that cannot be filled on their day, the
	// earliest due first.
	Shortfalls []PromiseShortfall `json:"shortfalls"`
	// Timeline holds each day the position changes, from today on.
	Timeline []PromiseDay `json:"timeline"`
}

func promiseDay(t time.Time) string { return t.Format(time.DateOnly) }

func roundQty(v float64) float64 { return math.Round(v*10000) / 10000 }

// Promise works out what of a product can still be promised, and which open
// orders cannot be filled on their day.
//
// Stock goes to the open orders in the order they fall due (an order past its
// day, or with none, is due today; among equals the order entered first).
// Each day's receipts arrive before that day's orders are filled. An order
// that finds too little waits, and is covered on the day enough has arrived
// for it and for every order due before it. What can be promised to a new
// order for a given day is the lowest balance from that day on: stock that
// later promised orders will need is not offered twice.
//
// Only purchase orders with an expected day from today on count as supply.
// An overdue or undated order is reported, not promised against.
func Promise(in PromiseInput) PromiseResult {
	out := PromiseResult{
		Available:  roundQty(in.OnHand - in.Reserved),
		Shortfalls: []PromiseShortfall{},
		Timeline:   []PromiseDay{},
	}

	receipts := map[time.Time]float64{}
	for _, s := range in.Supplies {
		switch {
		case s.Quantity <= 0:
		case s.Day.IsZero():
			out.UndatedIncoming += s.Quantity
		case s.Day.Before(in.Today):
			out.OverdueIncoming += s.Quantity
		default:
			receipts[s.Day] += s.Quantity
			out.Incoming += s.Quantity
		}
	}

	demands := make([]PromiseDemand, 0, len(in.Demands))
	for _, d := range in.Demands {
		if d.Quantity <= 0 {
			continue
		}
		if d.Due.Before(in.Today) {
			d.Due = in.Today
		}
		demands = append(demands, d)
		out.Committed += d.Quantity
	}
	sort.SliceStable(demands, func(i, j int) bool {
		if !demands[i].Due.Equal(demands[j].Due) {
			return demands[i].Due.Before(demands[j].Due)
		}
		return demands[i].OrderID < demands[j].OrderID
	})

	days := map[time.Time]bool{in.Today: true}
	for day := range receipts {
		days[day] = true
	}
	for _, d := range demands {
		days[d.Due] = true
	}
	ordered := make([]time.Time, 0, len(days))
	for day := range days {
		ordered = append(ordered, day)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Before(ordered[j]) })

	// waiting are the lines stock has not covered yet, the earliest due first:
	// each index into out.Shortfalls with what it still lacks.
	type backlog struct {
		shortfall int
		lacking   float64
		due       time.Time
	}
	var waiting []backlog
	var owed float64
	balance := in.OnHand - in.Reserved
	next := 0
	for _, day := range ordered {
		row := PromiseDay{Day: promiseDay(day), Receipts: roundQty(receipts[day])}
		// What arrives goes first to the orders already waiting. The balance
		// has what they lack taken off already; adding it back shows what is
		// really there to hand out (nothing, while more is set aside than held).
		balance += receipts[day]
		spare := math.Max(0, math.Min(receipts[day], balance+owed))
		for len(waiting) > 0 && spare > 1e-9 {
			head := &waiting[0]
			given := math.Min(spare, head.lacking)
			head.lacking -= given
			spare -= given
			owed -= given
			if head.lacking > 1e-9 {
				break
			}
			sf := &out.Shortfalls[head.shortfall]
			sf.CoveredOn = promiseDay(day)
			sf.DaysLate = int(math.Round(day.Sub(head.due).Hours() / 24))
			waiting = waiting[1:]
		}
		for next < len(demands) && demands[next].Due.Equal(day) {
			d := demands[next]
			next++
			row.Demand += d.Quantity
			free := math.Max(0, balance)
			balance -= d.Quantity
			if short := d.Quantity - free; short > 1e-9 {
				out.Shortfalls = append(out.Shortfalls, PromiseShortfall{
					OrderID: d.OrderID, Due: promiseDay(d.Due), Quantity: roundQty(d.Quantity), Short: roundQty(short),
				})
				out.Short += short
				owed += short
				waiting = append(waiting, backlog{shortfall: len(out.Shortfalls) - 1, lacking: short, due: d.Due})
			}
		}
		row.Demand, row.Balance = roundQty(row.Demand), roundQty(balance)
		out.Timeline = append(out.Timeline, row)
	}
	for _, w := range waiting {
		out.Unfilled += w.lacking
	}

	// The lowest balance from each day on.
	lowest := math.Inf(1)
	for i := len(out.Timeline) - 1; i >= 0; i-- {
		lowest = math.Min(lowest, out.Timeline[i].Balance)
		out.Timeline[i].Promisable = roundQty(math.Max(0, lowest))
	}
	if len(out.Timeline) > 0 {
		out.PromisableNow = out.Timeline[0].Promisable
	}
	out.Committed, out.Incoming = roundQty(out.Committed), roundQty(out.Incoming)
	out.OverdueIncoming, out.UndatedIncoming = roundQty(out.OverdueIncoming), roundQty(out.UndatedIncoming)
	out.Short, out.Unfilled = roundQty(out.Short), roundQty(out.Unfilled)
	return out
}
