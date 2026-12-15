package service

import (
	"math"
	"sort"
	"time"
)

// Cash forecast defaults and bounds.
const (
	DefaultForecastWeeks = 13
	maxForecastWeeks     = 26
	// forecastTopItems is how many of the largest expected receipts and
	// payments are listed with the forecast.
	forecastTopItems = 8
)

// CashItem is one open receivable or payable: what is still owed in base
// currency (negative for a credit note or an unapplied payment), the day it
// falls due and the day it was issued. Days are midnight UTC of the company's
// calendar date; a zero Due means the document has none.
type CashItem struct {
	ID      string
	Number  string
	PartyID string
	Date    time.Time
	Due     time.Time
	Amount  float64
}

// CashAssumptions are the planner's levers.
type CashAssumptions struct {
	// Weeks is how many weeks to project, starting with the current one.
	Weeks int `json:"weeks"`
	// CollectionSlipDays moves every receipt this many days past its due
	// date: customers paying late.
	CollectionSlipDays int `json:"collection_slip_days"`
	// OverdueCollectionPercent is the share of the receivables already past
	// due that is counted on at all.
	OverdueCollectionPercent float64 `json:"overdue_collection_percent"`
}

// CashWeek is one week of the forecast, Monday to Sunday.
type CashWeek struct {
	Start       string  `json:"start"`
	End         string  `json:"end"`
	Opening     float64 `json:"opening"`
	Receipts    float64 `json:"receipts"`
	Payments    float64 `json:"payments"`
	Net         float64 `json:"net"`
	Closing     float64 `json:"closing"`
	ReceiptDocs int     `json:"receipt_docs"`
	PaymentDocs int     `json:"payment_docs"`
}

// ExpectedCash is one open document placed in the forecast.
type ExpectedCash struct {
	ID      string `json:"id"`
	Number  string `json:"number"`
	PartyID string `json:"party_id"`
	// Side is "receipt" or "payment".
	Side string `json:"side"`
	// Due is the document's due day; Expected the day the forecast counts the
	// cash on. Overdue: it was already past due today.
	Due      string  `json:"due"`
	Expected string  `json:"expected"`
	Amount   float64 `json:"amount"`
	Overdue  bool    `json:"overdue"`
}

// CashForecast projects the cash position week by week from what customers
// owe and what is owed to suppliers.
type CashForecast struct {
	AsOf        string          `json:"as_of"`
	Assumptions CashAssumptions `json:"assumptions"`
	OpeningCash float64         `json:"opening_cash"`
	Weeks       []CashWeek      `json:"weeks"`
	ClosingCash float64         `json:"closing_cash"`
	// LowestCash is the lowest week-end balance and LowestWeek the week it
	// falls in.
	LowestCash float64 `json:"lowest_cash"`
	LowestWeek string  `json:"lowest_week"`
	// ShortfallWeek is the first week that ends below zero; empty when none does.
	ShortfallWeek string `json:"shortfall_week"`
	// OverdueReceivables is everything customers owe past its due day, and
	// OverdueCounted the part of it the forecast counts on. OverduePayables
	// is what is owed to suppliers past its due day: all of it is paid in the
	// first week.
	OverdueReceivables float64 `json:"overdue_receivables"`
	OverdueCounted     float64 `json:"overdue_counted"`
	OverduePayables    float64 `json:"overdue_payables"`
	// LaterReceipts and LaterPayments fall after the last week.
	LaterReceipts float64 `json:"later_receipts"`
	LaterPayments float64 `json:"later_payments"`
	// CustomerCredits is the credit customers hold beyond everything they owe
	// and SupplierCredits the credit held with suppliers beyond everything
	// owed to them. Neither is in the weeks: no document says when, or
	// whether, it turns into cash.
	CustomerCredits float64 `json:"customer_credits"`
	SupplierCredits float64 `json:"supplier_credits"`
	// Largest are the biggest receipts and payments inside the weeks.
	Largest []ExpectedCash `json:"largest"`
}

func cashDay(t time.Time) string { return t.Format("2006-01-02") }

func mondayOf(day time.Time) time.Time {
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

func roundCash(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

// netCredits takes each party's credit notes and unapplied payments (the
// negative items) off that party's own documents, the one due first before
// the next, as they will be settled. It returns what is still to pay on each
// document, the credit left over once a party owes nothing more, and the
// credits that name no party (there is nothing of theirs to set them against).
func netCredits(items []CashItem, decimals int) (open []CashItem, unused float64, loose []CashItem) {
	credit := map[string]float64{}
	byParty := map[string][]CashItem{}
	var parties []string
	for _, item := range items {
		switch {
		case item.Amount < 0 && item.PartyID == "":
			loose = append(loose, item)
		case item.Amount < 0:
			credit[item.PartyID] -= item.Amount
		case item.Amount > 0:
			if _, seen := byParty[item.PartyID]; !seen {
				parties = append(parties, item.PartyID)
			}
			byParty[item.PartyID] = append(byParty[item.PartyID], item)
		}
	}
	sort.Strings(parties)
	dueOf := func(item CashItem) time.Time {
		if item.Due.IsZero() {
			return item.Date
		}
		return item.Due
	}
	for _, party := range parties {
		docs := byParty[party]
		left := credit[party]
		delete(credit, party)
		if left > 0 {
			sort.SliceStable(docs, func(i, j int) bool {
				if a, b := dueOf(docs[i]), dueOf(docs[j]); !a.Equal(b) {
					return a.Before(b)
				}
				return docs[i].ID < docs[j].ID
			})
		}
		for _, doc := range docs {
			if left > 0 {
				used := math.Min(left, doc.Amount)
				left -= used
				doc.Amount = roundCash(doc.Amount-used, decimals)
			}
			if doc.Amount > 0 {
				open = append(open, doc)
			}
		}
		unused += left
	}
	// Credit of a party with no open document at all.
	for _, left := range credit {
		unused += left
	}
	return open, unused, loose
}

// BuildCashForecast places every open receivable and payable in the week its
// cash is expected and runs the balance forward from the cash held today.
//
// A party's credit notes and unapplied payments first come off that party's
// own documents, the one due first before the next (see netCredits): the cash
// expected is what is left to pay, in the week that document falls in. Credit
// beyond everything a party owes is reported apart and not placed; a credit
// that names no party comes off the first week of its side.
//
// A receivable is expected on its due day plus the collection slip (its issue
// day when it has no due day). One already past due is expected a slip after
// today, and only OverdueCollectionPercent of it is counted. A payable is
// paid on its due day; one already past due is paid this week.
//
// Amounts are rounded to decimals, the base currency's minor units.
func BuildCashForecast(opening float64, receivables, payables []CashItem, today time.Time, a CashAssumptions, decimals int) CashForecast {
	weeks := a.Weeks
	if weeks <= 0 {
		weeks = DefaultForecastWeeks
	}
	weeks = min(weeks, maxForecastWeeks)
	slip := max(a.CollectionSlipDays, 0)
	share := math.Min(math.Max(a.OverdueCollectionPercent, 0), 100) / 100
	a.Weeks, a.CollectionSlipDays, a.OverdueCollectionPercent = weeks, slip, share*100

	first := mondayOf(today)
	out := CashForecast{
		AsOf: cashDay(today), Assumptions: a, OpeningCash: roundCash(opening, decimals),
		Weeks: make([]CashWeek, weeks), Largest: []ExpectedCash{},
	}
	receipts := make([]float64, weeks)
	payments := make([]float64, weeks)
	for i := range out.Weeks {
		start := first.AddDate(0, 0, 7*i)
		out.Weeks[i].Start, out.Weeks[i].End = cashDay(start), cashDay(start.AddDate(0, 0, 6))
	}
	weekOf := func(day time.Time) int { return int(day.Sub(first).Hours()/24) / 7 }

	var placed []ExpectedCash
	place := func(item CashItem, side string) {
		due := item.Due
		if due.IsZero() {
			due = item.Date
		}
		overdue := due.Before(today)
		expected, amount := due, item.Amount
		switch {
		case item.Amount < 0:
			// A credit of no named party: settled against whatever is paid next.
			expected, overdue = today, false
		case side == "receipt" && overdue:
			out.OverdueReceivables += item.Amount
			amount = item.Amount * share
			out.OverdueCounted += amount
			expected = today.AddDate(0, 0, slip)
		case side == "receipt":
			expected = due.AddDate(0, 0, slip)
		case overdue:
			out.OverduePayables += item.Amount
			expected = today
		}
		w := weekOf(expected)
		if w >= weeks {
			if side == "receipt" {
				out.LaterReceipts += amount
			} else {
				out.LaterPayments += amount
			}
			return
		}
		if side == "receipt" {
			receipts[w] += amount
			out.Weeks[w].ReceiptDocs++
		} else {
			payments[w] += amount
			out.Weeks[w].PaymentDocs++
		}
		if amount > 0 {
			placed = append(placed, ExpectedCash{
				ID: item.ID, Number: item.Number, PartyID: item.PartyID, Side: side,
				Due: cashDay(due), Expected: cashDay(expected), Amount: roundCash(amount, decimals), Overdue: overdue,
			})
		}
	}
	for _, side := range []string{"receipt", "payment"} {
		items := receivables
		if side == "payment" {
			items = payables
		}
		open, unused, loose := netCredits(items, decimals)
		for _, item := range open {
			place(item, side)
		}
		for _, item := range loose {
			place(item, side)
		}
		if side == "receipt" {
			out.CustomerCredits = roundCash(unused, decimals)
		} else {
			out.SupplierCredits = roundCash(unused, decimals)
		}
	}

	balance := opening
	out.LowestCash = math.Inf(1)
	for i := range out.Weeks {
		w := &out.Weeks[i]
		w.Opening = roundCash(balance, decimals)
		w.Receipts, w.Payments = roundCash(receipts[i], decimals), roundCash(payments[i], decimals)
		w.Net = roundCash(receipts[i]-payments[i], decimals)
		balance += receipts[i] - payments[i]
		w.Closing = roundCash(balance, decimals)
		if w.Closing < out.LowestCash {
			out.LowestCash, out.LowestWeek = w.Closing, w.Start
		}
		if out.ShortfallWeek == "" && w.Closing < 0 {
			out.ShortfallWeek = w.Start
		}
	}
	out.ClosingCash = roundCash(balance, decimals)
	out.OverdueReceivables = roundCash(out.OverdueReceivables, decimals)
	out.OverdueCounted = roundCash(out.OverdueCounted, decimals)
	out.OverduePayables = roundCash(out.OverduePayables, decimals)
	out.LaterReceipts = roundCash(out.LaterReceipts, decimals)
	out.LaterPayments = roundCash(out.LaterPayments, decimals)

	sort.SliceStable(placed, func(i, j int) bool {
		a, b := placed[i], placed[j]
		switch {
		case a.Amount != b.Amount:
			return a.Amount > b.Amount
		case a.Expected != b.Expected:
			return a.Expected < b.Expected
		case a.Side != b.Side:
			return a.Side < b.Side
		default:
			return a.ID < b.ID
		}
	})
	if len(placed) > forecastTopItems {
		placed = placed[:forecastTopItems]
	}
	out.Largest = append(out.Largest, placed...)
	return out
}
