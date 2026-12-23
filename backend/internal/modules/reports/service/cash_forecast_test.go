package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func cday(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func rec(id, due string, amount float64) CashItem {
	return CashItem{ID: id, Number: "INV-" + id, PartyID: "c-" + id, Due: cday(due), Date: cday("2026-08-01"), Amount: amount}
}

// Today is Wednesday 2026-09-02; the first week runs from Monday 31 August.
var cashToday = cday("2026-09-02")

func full() CashAssumptions { return CashAssumptions{OverdueCollectionPercent: 100} }

func TestBuildCashForecastRunsTheBalanceForward(t *testing.T) {
	receivables := []CashItem{
		rec("r1", "2026-09-04", 500),  // this week
		rec("r2", "2026-09-10", 1200), // next week
		rec("r3", "2026-12-25", 900),  // beyond 13 weeks
	}
	payables := []CashItem{
		rec("p1", "2026-09-03", 2000), // this week
		rec("p2", "2026-09-16", 300),  // third week
	}
	got := BuildCashForecast(1000, receivables, payables, cashToday, full(), 2)
	if got.AsOf != "2026-09-02" || got.OpeningCash != 1000 || len(got.Weeks) != 13 || got.Assumptions.Weeks != 13 {
		t.Fatalf("forecast = %+v", got)
	}
	w := got.Weeks
	if w[0].Start != "2026-08-31" || w[0].End != "2026-09-06" || w[12].Start != "2026-11-23" {
		t.Fatalf("weeks run %s..%s to %s, want Monday 31 August first", w[0].Start, w[0].End, w[12].Start)
	}
	if w[0].Opening != 1000 || w[0].Receipts != 500 || w[0].Payments != 2000 || w[0].Net != -1500 || w[0].Closing != -500 ||
		w[0].ReceiptDocs != 1 || w[0].PaymentDocs != 1 {
		t.Fatalf("week 1 = %+v", w[0])
	}
	if w[1].Opening != -500 || w[1].Receipts != 1200 || w[1].Closing != 700 {
		t.Fatalf("week 2 = %+v", w[1])
	}
	if w[2].Payments != 300 || w[2].Closing != 400 || w[12].Closing != 400 {
		t.Fatalf("week 3 = %+v, last = %+v", w[2], w[12])
	}
	if got.ClosingCash != 400 || got.LowestCash != -500 || got.LowestWeek != "2026-08-31" || got.ShortfallWeek != "2026-08-31" {
		t.Fatalf("closing %v, lowest %v in %s, shortfall %q", got.ClosingCash, got.LowestCash, got.LowestWeek, got.ShortfallWeek)
	}
	if got.LaterReceipts != 900 || got.LaterPayments != 0 {
		t.Fatalf("later = %v / %v, want the December invoice outside the weeks", got.LaterReceipts, got.LaterPayments)
	}
	// Largest first: the 2000 payment, then the 1200 and 500 receipts, then the 300 payment.
	if len(got.Largest) != 4 || got.Largest[0].ID != "p1" || got.Largest[0].Side != "payment" ||
		got.Largest[1].ID != "r2" || got.Largest[3].ID != "p2" {
		t.Fatalf("largest = %+v", got.Largest)
	}
}

func TestBuildCashForecastOverdueAndSlip(t *testing.T) {
	receivables := []CashItem{
		rec("old", "2026-08-10", 1000), // past due
		rec("new", "2026-09-04", 400),  // due Friday
	}
	payables := []CashItem{rec("bill", "2026-08-20", 250)} // past due: paid this week

	t.Run("all of it, on time", func(t *testing.T) {
		got := BuildCashForecast(0, receivables, payables, cashToday, full(), 2)
		if got.Weeks[0].Receipts != 1400 || got.Weeks[0].Payments != 250 {
			t.Fatalf("week 1 = %+v", got.Weeks[0])
		}
		if got.OverdueReceivables != 1000 || got.OverdueCounted != 1000 || got.OverduePayables != 250 {
			t.Fatalf("overdue = %v counted %v, payables %v", got.OverdueReceivables, got.OverdueCounted, got.OverduePayables)
		}
		if got.ShortfallWeek != "" {
			t.Fatalf("shortfall = %q, want none", got.ShortfallWeek)
		}
	})

	t.Run("half of what is overdue, everyone ten days late", func(t *testing.T) {
		got := BuildCashForecast(0, receivables, payables, cashToday,
			CashAssumptions{CollectionSlipDays: 10, OverdueCollectionPercent: 50}, 2)
		// Nothing arrives this week; the payable still leaves.
		if got.Weeks[0].Receipts != 0 || got.Weeks[0].Payments != 250 || got.Weeks[0].Closing != -250 {
			t.Fatalf("week 1 = %+v", got.Weeks[0])
		}
		// 2 + 10 September = the 12th (week 2), for half the overdue invoice;
		// 4 + 10 = the 14th (week 3) for the one due Friday.
		if got.Weeks[1].Receipts != 500 || got.Weeks[2].Receipts != 400 {
			t.Fatalf("weeks 2 and 3 = %+v / %+v", got.Weeks[1], got.Weeks[2])
		}
		if got.OverdueReceivables != 1000 || got.OverdueCounted != 500 {
			t.Fatalf("overdue = %v counted %v", got.OverdueReceivables, got.OverdueCounted)
		}
		if got.ShortfallWeek != "2026-08-31" || got.LowestCash != -250 {
			t.Fatalf("shortfall %q, lowest %v", got.ShortfallWeek, got.LowestCash)
		}
		var old ExpectedCash
		for _, e := range got.Largest {
			if e.ID == "old" {
				old = e
			}
		}
		if old.Amount != 500 || !old.Overdue || old.Due != "2026-08-10" || old.Expected != "2026-09-12" {
			t.Fatalf("overdue invoice placed as %+v", old)
		}
	})

	t.Run("none of what is overdue", func(t *testing.T) {
		got := BuildCashForecast(0, receivables, nil, cashToday, CashAssumptions{}, 2)
		if got.Weeks[0].Receipts != 400 || got.OverdueCounted != 0 || got.OverdueReceivables != 1000 {
			t.Fatalf("week 1 = %+v, counted %v", got.Weeks[0], got.OverdueCounted)
		}
	})
}

func TestBuildCashForecastCreditsAndUndatedItems(t *testing.T) {
	receivables := []CashItem{
		rec("inv", "2026-09-10", 1000),
		{ID: "credit", Date: cday("2026-08-15"), Due: cday("2026-08-15"), Amount: -150}, // a credit note of no named customer
		{ID: "undated", Date: cday("2026-09-08"), Amount: 80},                           // no due day: its issue day
	}
	payables := []CashItem{
		rec("bill", "2026-09-24", 600),
		{ID: "prepaid", Date: cday("2026-07-01"), Amount: -100}, // paid in advance, to nobody named
	}
	got := BuildCashForecast(0, receivables, payables, cashToday, full(), 2)
	// A credit with no party comes off this week's side and is not overdue.
	if got.Weeks[0].Receipts != -150 || got.Weeks[0].Payments != -100 || got.Weeks[0].Closing != -50 {
		t.Fatalf("week 1 = %+v", got.Weeks[0])
	}
	if got.Weeks[1].Receipts != 1080 || got.Weeks[3].Payments != 600 {
		t.Fatalf("week 2 = %+v, week 4 = %+v", got.Weeks[1], got.Weeks[3])
	}
	if got.OverdueReceivables != 0 || got.OverduePayables != 0 {
		t.Fatalf("credits are not overdue: %v / %v", got.OverdueReceivables, got.OverduePayables)
	}
	for _, e := range got.Largest {
		if e.Amount <= 0 {
			t.Fatalf("credits are not listed among the largest: %+v", e)
		}
	}
}

// A customer's credit is settled against that customer's own invoices: it
// lowers the cash expected in the weeks those fall due, not this week's
// receipts from everyone else.
func TestBuildCashForecastNetsCreditsAgainstTheirOwnParty(t *testing.T) {
	at := func(id, party, due string, amount float64) CashItem {
		return CashItem{ID: id, Number: id, PartyID: party, Date: cday("2026-08-01"), Due: cday(due), Amount: amount}
	}
	receivables := []CashItem{
		at("a-late", "acme", "2026-09-24", 400), // week 4
		at("a-soon", "acme", "2026-09-10", 300), // week 2
		at("a-credit", "acme", "2026-08-20", -500),
		at("b-inv", "bolt", "2026-09-03", 250),        // week 1
		at("c-credit", "crest", "2026-08-01", -90),    // owes nothing: their money
		at("d-inv", "dune", "2026-09-17", 100.10),     // week 3
		at("d-credit", "dune", "2026-09-01", -100.10), // covers it to the cent
	}
	payables := []CashItem{
		at("s-bill", "supplier", "2026-09-11", 700), // week 2
		at("s-credit", "supplier", "2026-08-30", -1000),
	}
	got := BuildCashForecast(0, receivables, payables, cashToday, full(), 2)
	// Acme's 500 covers the 300 due first and 200 of the 400: 200 in week 4.
	if got.Weeks[0].Receipts != 250 || got.Weeks[1].Receipts != 0 || got.Weeks[3].Receipts != 200 {
		t.Fatalf("receipts by week = %v, %v, %v; want 250, 0, 200", got.Weeks[0].Receipts, got.Weeks[1].Receipts, got.Weeks[3].Receipts)
	}
	if got.Weeks[0].ReceiptDocs != 1 || got.Weeks[1].ReceiptDocs != 0 || got.Weeks[3].ReceiptDocs != 1 {
		t.Fatalf("an invoice a credit covers is not an expected receipt: %+v", got.Weeks[:4])
	}
	if got.Weeks[2].Receipts != 0 || got.Weeks[2].ReceiptDocs != 0 {
		t.Fatalf("an invoice covered to the cent left a residue: %+v", got.Weeks[2])
	}
	if got.CustomerCredits != 90 {
		t.Fatalf("customer credits = %v, want the 90 Crest holds", got.CustomerCredits)
	}
	// The supplier's credit covers the bill; the 300 beyond it is not cash.
	if got.Weeks[1].Payments != 0 || got.Weeks[0].Payments != 0 || got.SupplierCredits != 300 {
		t.Fatalf("payments = %v / %v, supplier credits %v", got.Weeks[0].Payments, got.Weeks[1].Payments, got.SupplierCredits)
	}
	if got.ClosingCash != 450 {
		t.Fatalf("closing cash = %v, want 450", got.ClosingCash)
	}
	for _, e := range got.Largest {
		if e.ID == "a-soon" || e.ID == "s-bill" || e.ID == "d-inv" {
			t.Fatalf("a covered document is listed as expected cash: %+v", e)
		}
		if e.ID == "a-late" && e.Amount != 200 {
			t.Fatalf("the part-covered invoice is listed at %v, want 200", e.Amount)
		}
	}
}

func TestBuildCashForecastOrdersEqualAmountsTheSameEveryTime(t *testing.T) {
	a := []CashItem{rec("b", "2026-09-04", 100), rec("a", "2026-09-04", 100), rec("c", "2026-09-04", 100)}
	b := []CashItem{a[2], a[0], a[1]}
	first := BuildCashForecast(0, a, nil, cashToday, full(), 2).Largest
	second := BuildCashForecast(0, b, nil, cashToday, full(), 2).Largest
	for i := range first {
		if first[i].ID != second[i].ID || first[i].ID != string(rune('a'+i)) {
			t.Fatalf("largest = %+v then %+v, want a, b, c both times", first, second)
		}
	}
}

func TestBuildCashForecastBoundsAndRounding(t *testing.T) {
	got := BuildCashForecast(10.005, []CashItem{rec("r", "2026-09-04", 0.335)}, nil, cashToday,
		CashAssumptions{Weeks: 99, CollectionSlipDays: -5, OverdueCollectionPercent: 250}, 2)
	if len(got.Weeks) != 26 || got.Assumptions.Weeks != 26 || got.Assumptions.CollectionSlipDays != 0 || got.Assumptions.OverdueCollectionPercent != 100 {
		t.Fatalf("assumptions = %+v over %d weeks", got.Assumptions, len(got.Weeks))
	}
	if got.OpeningCash != 10.01 || got.Weeks[0].Receipts != 0.34 || got.Weeks[0].Closing != 10.34 {
		t.Fatalf("rounded = opening %v, week 1 %+v", got.OpeningCash, got.Weeks[0])
	}
	// Three decimals for a currency that has them.
	if dinar := BuildCashForecast(1.2345, nil, nil, cashToday, full(), 3); dinar.OpeningCash != 1.235 || dinar.LowestCash != 1.235 {
		t.Fatalf("three decimals = %+v", dinar)
	}
	empty := BuildCashForecast(0, nil, nil, cashToday, CashAssumptions{Weeks: 4}, 2)
	if len(empty.Weeks) != 4 || empty.LowestCash != 0 || empty.LowestWeek != "2026-08-31" || empty.Largest == nil {
		t.Fatalf("empty = %+v", empty)
	}
	// On a Monday the first week starts that day; on a Sunday, six days before.
	if w := BuildCashForecast(0, nil, nil, cday("2026-09-07"), full(), 2).Weeks[0]; w.Start != "2026-09-07" {
		t.Fatalf("Monday start = %s", w.Start)
	}
	if w := BuildCashForecast(0, nil, nil, cday("2026-09-06"), full(), 2).Weeks[0]; w.Start != "2026-08-31" {
		t.Fatalf("Sunday start = %s", w.Start)
	}
}

// ledgerAndItems serves finance's ledger totals and open items.
type ledgerAndItems struct {
	plugincaps.FinanceLookupPort
	ledger   []plugincaps.FinanceLedgerAggregateRow
	items    map[string][]plugincaps.FinanceOpenItem
	ledgerTo string
}

func (l *ledgerAndItems) AggregateLedgers(_ context.Context, _, _, _, dateTo string) ([]plugincaps.FinanceLedgerAggregateRow, error) {
	l.ledgerTo = dateTo
	return l.ledger, nil
}

func (l *ledgerAndItems) OpenItems(_ context.Context, _, _, side string, _ time.Time) ([]plugincaps.FinanceOpenItem, error) {
	return l.items[side], nil
}

func cashForecastService(lookup *ledgerAndItems, company map[string]any) ReportService {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinanceLookup, lookup)
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	repo := newMockRepo()
	repo.seed("Company", company)
	return NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg}))
}

// The forecast opens with the ledger's cash and bank balance (receivables
// and other assets are not cash) and places each open item by its due day.
func TestGetCashForecast(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	lookup := &ledgerAndItems{
		ledger: []plugincaps.FinanceLedgerAggregateRow{
			{AccountID: "bank", AccountType: "asset", AccountSubtype: "cash", Debit: 5000, Credit: 1500},
			{AccountID: "transit", AccountType: "asset", AccountSubtype: "cash_in_transit", Debit: 250},
			{AccountID: "ar", AccountType: "asset", AccountSubtype: "accounts_receivable", Debit: 9000},
			{AccountID: "sales", AccountType: "revenue", Credit: 9000},
		},
		items: map[string][]plugincaps.FinanceOpenItem{
			plugincaps.SubledgerReceivable: {
				{Kind: "invoice", ID: "inv-1", Number: "INV-1", PartyID: "cust-1", Amount: 1200.555, Date: today.AddDate(0, 0, -5), DueDate: today.AddDate(0, 0, 9)},
				{Kind: "invoice", ID: "inv-old", Number: "INV-0", PartyID: "cust-2", Amount: 800, Date: today.AddDate(0, 0, -60), DueDate: today.AddDate(0, 0, -30)},
			},
			plugincaps.SubledgerPayable: {
				{Kind: "invoice", ID: "bill-1", Number: "BILL-1", PartyID: "sup-1", Amount: 2000, Date: today.AddDate(0, 0, -3), DueDate: today.AddDate(0, 0, 2)},
			},
		},
	}
	svc := cashForecastService(lookup, map[string]any{"id": "company-test", "currency": "EGP"})

	half := 50.0
	got, err := svc.GetCashForecast(testCtx(), CashForecastRequest{Weeks: 4, CollectionSlipDays: 7, OverdueCollectionPercent: &half})
	if err != nil {
		t.Fatal(err)
	}
	if got.OpeningCash != 3750 || lookup.ledgerTo != today.Format(time.DateOnly) {
		t.Fatalf("opening cash = %v as of %q, want the cash and bank balance (3750) as of today", got.OpeningCash, lookup.ledgerTo)
	}
	if len(got.Weeks) != 4 || got.Assumptions != (CashAssumptions{Weeks: 4, CollectionSlipDays: 7, OverdueCollectionPercent: 50}) {
		t.Fatalf("assumptions = %+v over %d weeks", got.Assumptions, len(got.Weeks))
	}
	var receipts, payments float64
	for _, w := range got.Weeks {
		receipts += w.Receipts
		payments += w.Payments
	}
	// 1200.56 (rounded to piastres) plus half of the overdue 800; the bill in full.
	if receipts != 1600.56 || payments != 2000 || got.ClosingCash != 3350.56 {
		t.Fatalf("receipts %v, payments %v, closing %v", receipts, payments, got.ClosingCash)
	}
	if got.OverdueReceivables != 800 || got.OverdueCounted != 400 || got.ShortfallWeek != "" {
		t.Fatalf("overdue %v counted %v, shortfall %q", got.OverdueReceivables, got.OverdueCounted, got.ShortfallWeek)
	}
	if len(got.Largest) != 3 || got.Largest[0].ID != "bill-1" || got.Largest[0].Number != "BILL-1" || got.Largest[0].PartyID != "sup-1" {
		t.Fatalf("largest = %+v", got.Largest)
	}

	// Defaults: 13 weeks, on time, everything overdue counted.
	plain, err := svc.GetCashForecast(testCtx(), CashForecastRequest{})
	if err != nil || len(plain.Weeks) != 13 || plain.OverdueCounted != 800 || plain.Assumptions.OverdueCollectionPercent != 100 {
		t.Fatalf("defaults = %+v, %v", plain, err)
	}

	over := 101.0
	for name, req := range map[string]CashForecastRequest{
		"too many weeks":        {Weeks: 27},
		"negative weeks":        {Weeks: -1},
		"a negative slip":       {CollectionSlipDays: -1},
		"a slip of half a year": {CollectionSlipDays: 121},
		"more than all of it":   {OverdueCollectionPercent: &over},
	} {
		if _, err := svc.GetCashForecast(testCtx(), req); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}
