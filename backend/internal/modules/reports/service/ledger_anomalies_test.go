package service

import (
	"fmt"
	"math"
	"testing"
)

var (
	ledgerToday = cd("2026-12-01")
	ledgerFrom  = cd("2026-09-02")
)

// entry is a two-line journal: amount debited to one account, credited to another.
func entry(id, date, debit, credit string, amount float64) LedgerJournal {
	return LedgerJournal{
		ID: id, Number: "JV-" + id, Date: cd(date), Posted: cd(date),
		Lines: []LedgerLine{{AccountID: debit, Debit: amount}, {AccountID: credit, Credit: amount}},
	}
}

func byHand(j LedgerJournal) LedgerJournal {
	j.Manual = true
	return j
}

// rentHistory is a year of monthly office costs between 280 and 340, paid
// from a bank account that also takes in sales, and pays suppliers, in
// thousands.
func rentHistory() []LedgerJournal {
	amounts := []float64{300, 310, 295, 320, 305, 290, 315, 330, 285, 300, 340, 280}
	out := make([]LedgerJournal, 0, 3*len(amounts))
	for month, amount := range amounts {
		out = append(out,
			entry(fmt.Sprintf("h%02d", month), fmt.Sprintf("2025-%02d-15", month+1), "office", "bank", amount),
			entry(fmt.Sprintf("s%02d", month), fmt.Sprintf("2025-%02d-20", month+1), "bank", "revenue", 6000+900*float64(month)),
			entry(fmt.Sprintf("p%02d", month), fmt.Sprintf("2025-%02d-25", month+1), "payable", "bank", 4000+1000*float64(month)),
		)
	}
	return out
}

func flagged(t *testing.T, flags []LedgerFlag, id string) LedgerFlag {
	t.Helper()
	for _, f := range flags {
		if f.JournalID == id {
			return f
		}
	}
	t.Fatalf("journal %q was not flagged; flagged: %d", id, len(flags))
	return LedgerFlag{}
}

func kinds(f LedgerFlag) string {
	out := ""
	for i, r := range f.Reasons {
		if i > 0 {
			out += ","
		}
		out += r.Kind
	}
	return out
}

func TestDetectAnomalies_AnAmountFarAboveWhatTheAccountTakes(t *testing.T) {
	journals := append(rentHistory(),
		entry("usual", "2026-10-15", "office", "bank", 325),
		entry("double", "2026-10-20", "office", "bank", 640), // twice: high, not far out
		entry("huge", "2026-11-03", "office", "bank", 12400),
	)
	flags, summary := DetectAnomalies(journals, ledgerFrom, ledgerToday)
	if len(flags) != 1 || summary.Journals != 3 || summary.Flagged != 1 || summary.ByKind[AnomalyAmount] != 1 {
		t.Fatalf("flags = %+v, summary = %+v; want only the 12,400", flags, summary)
	}
	huge := flagged(t, flags, "huge")
	reason := huge.Reasons[0]
	if reason.Kind != AnomalyAmount || reason.AccountID != "office" || reason.Amount != 12400 || reason.Severity != SeverityHigh {
		t.Fatalf("reason = %+v", reason)
	}
	// The account's typical amount: the middle of its history.
	if reason.Typical < 300 || reason.Typical > 310 {
		t.Fatalf("typical = %v, want about 305", reason.Typical)
	}
	if huge.Amount != 12400 || huge.Severity != SeverityHigh || huge.Date != "2026-11-03" {
		t.Fatalf("flag = %+v", huge)
	}
}

func TestDetectAnomalies_AnEqualBalancingLineDoesNotChangeTheReportedAccount(t *testing.T) {
	huge := entry("huge", "2026-11-03", "office", "bank", 12400)
	huge.Lines[0], huge.Lines[1] = huge.Lines[1], huge.Lines[0]
	var history []LedgerJournal
	for month := 1; month <= 12; month++ {
		history = append(history, entry(fmt.Sprintf("rent-%d", month), fmt.Sprintf("2025-%02d-15", month), "office", "bank", 1000))
	}
	flags, _ := DetectAnomalies(append(history, huge), ledgerFrom, ledgerToday)
	flag := flagged(t, flags, "huge")
	if len(flag.Reasons) != 1 || flag.Reasons[0].AccountID != "office" {
		t.Fatalf("reversing ledger line order changed the unusual amount account: %+v", flag.Reasons)
	}
}

func TestDetectAnomalies_AnAccountWithLittleHistoryIsNotJudged(t *testing.T) {
	journals := []LedgerJournal{
		entry("a", "2026-05-01", "fees", "bank", 50),
		entry("b", "2026-06-01", "fees", "bank", 55),
		entry("big", "2026-11-01", "fees", "bank", 90000),
	}
	if flags, _ := DetectAnomalies(journals, ledgerFrom, ledgerToday); len(flags) != 0 {
		t.Fatalf("flags = %+v, want none on two lines of history", flags)
	}
}

func TestDetectAnomalies_TheSameLinesTwiceInADay(t *testing.T) {
	first := byHand(entry("first", "2026-11-10", "office", "bank", 480))
	second := byHand(entry("second", "2026-11-10", "office", "bank", 480))
	// Not twins: another day, another amount, and a reversal of the first.
	otherDay := byHand(entry("other-day", "2026-11-11", "office", "bank", 480))
	otherSum := byHand(entry("other-sum", "2026-11-10", "office", "bank", 481))
	undo := byHand(entry("undo", "2026-11-10", "bank", "office", 480))
	undo.Reversal = true

	flags, summary := DetectAnomalies([]LedgerJournal{first, second, otherDay, otherSum, undo}, ledgerFrom, ledgerToday)
	if len(flags) != 2 || summary.ByKind[AnomalyDuplicate] != 2 || summary.Manual != 5 {
		t.Fatalf("flagged %d (%+v), want the pair", len(flags), summary)
	}
	a, b := flagged(t, flags, "first"), flagged(t, flags, "second")
	if a.Reasons[0].Severity != SeverityHigh || a.Reasons[0].TwinID != "second" || b.Reasons[0].TwinID != "first" {
		t.Fatalf("hand-entered pair = %+v / %+v", a.Reasons, b.Reasons)
	}
	if a.Reasons[0].Detail != "Posts the same lines on the same day as JV-second." {
		t.Fatalf("detail = %q", a.Reasons[0].Detail)
	}
}

// Every sale of one item at one price posts the same lines as the last: a
// shop's day is full of them, and none is a mistake.
func TestDetectAnomalies_IdenticalSystemJournalsAreNotDuplicates(t *testing.T) {
	var journals []LedgerJournal
	for sale := range 40 {
		journals = append(journals, entry(fmt.Sprintf("sale-%02d", sale), "2026-11-12", "cash", "revenue", 4.5))
	}
	if flags, _ := DetectAnomalies(journals, ledgerFrom, ledgerToday); len(flags) != 0 {
		t.Fatalf("flagged %d identical sales, want none", len(flags))
	}
	// Entered by hand on top of one the system wrote: the hand-entered one
	// is the question.
	keyed := byHand(entry("keyed", "2026-11-12", "cash", "revenue", 4.5))
	flags, _ := DetectAnomalies(append(journals, keyed), ledgerFrom, ledgerToday)
	if len(flags) != 1 || flags[0].JournalID != "keyed" || flags[0].Reasons[0].Kind != AnomalyDuplicate {
		t.Fatalf("a hand-entered copy of a sale = %+v", flags)
	}
}

// Voiding a document posts a reversal and leaves the first journal standing.
func TestMarkUndone(t *testing.T) {
	paidTwice := byHand(entry("pay-1", "2026-11-10", "bank", "receivable", 900))
	paidTwice.Document = "payment:p-1"
	again := byHand(entry("pay-2", "2026-11-10", "bank", "receivable", 900))
	again.Document = "payment:p-2"
	voided := entry("void", "2026-11-11", "receivable", "bank", 900)
	voided.Reversal, voided.Undoes = true, "payment:p-2"
	mistake := byHand(entry("mistake", "2026-11-15", "office", "bank", 99000))
	undo := byHand(entry("undo", "2026-11-16", "bank", "office", 99000))
	undo.Reversal, undo.Undoes = true, "journal:mistake"
	kept := byHand(entry("kept", "2026-11-17", "office", "bank", 310))

	journals := append(rentHistory(), paidTwice, again, voided, mistake, undo, kept)
	MarkUndone(journals)
	undone := map[string]bool{}
	for _, j := range journals {
		if j.Reversal {
			undone[j.ID] = true
		}
	}
	if len(undone) != 4 || !undone["pay-2"] || !undone["void"] || !undone["mistake"] || !undone["undo"] {
		t.Fatalf("undone = %v, want the voided payment, the mistake and their reversals", undone)
	}
	// The payment that stands is no longer a duplicate, and the mistake that
	// was taken back is not put forward again.
	if flags, _ := DetectAnomalies(journals, ledgerFrom, ledgerToday); len(flags) != 0 {
		t.Fatalf("flags = %+v, want none", flags)
	}
	MarkUndone(nil)
}

// What a bank account pays out says nothing about what it takes in.
func TestDetectAnomalies_EachSideOfAnAccountHasItsOwnUsual(t *testing.T) {
	var journals []LedgerJournal
	for day := 1; day <= 24; day++ {
		date := fmt.Sprintf("2026-%02d-%02d", 5+(day-1)/8, 1+(day-1)%8*3)
		journals = append(journals, entry(fmt.Sprintf("sale-%02d", day), date, "bank", "revenue", 20+float64(day%7)*10))
	}
	for month := 1; month <= 11; month++ {
		journals = append(journals, entry(fmt.Sprintf("rent-%02d", month), fmt.Sprintf("2026-%02d-01", month), "rent", "bank", 5000))
	}
	if flags, _ := DetectAnomalies(journals, ledgerFrom, ledgerToday); len(flags) != 0 {
		t.Fatalf("the monthly rent was flagged against the daily takings: %+v", flags[0])
	}
}

// More than half the lines at one price leave no median spread, and an
// amount the account has seen before is never unusual.
func TestDetectAnomalies_AnAmountSeenBeforeIsNotUnusual(t *testing.T) {
	var journals []LedgerJournal
	for n := range 20 {
		amount := 9.99
		if n%5 < 2 {
			amount = 99.90
		}
		journals = append(journals, entry(fmt.Sprintf("sub-%02d", n), fmt.Sprintf("2026-%02d-10", 1+n%8), "bank", "subscriptions", amount))
	}
	again := entry("again", "2026-11-10", "bank", "subscriptions", 99.90)
	if flags, _ := DetectAnomalies(append(journals, again), ledgerFrom, ledgerToday); len(flags) != 0 {
		t.Fatalf("the dearer plan was flagged: %+v", flags[0])
	}
	// Ten times the dearer plan is new to the account and far out.
	big := entry("big", "2026-11-11", "bank", "subscriptions", 999)
	flags, _ := DetectAnomalies(append(journals, big), ledgerFrom, ledgerToday)
	if len(flags) != 1 || flags[0].JournalID != "big" {
		t.Fatalf("flags = %+v, want the 999", flags)
	}
}

// Backdating puts a journal's date behind the window for good: it is found
// by the day it was entered.
func TestDetectAnomalies_AJournalEnteredNowForLongAgoIsJudged(t *testing.T) {
	old := byHand(entry("old", "2026-07-01", "office", "bank", 410))
	old.Posted = cd("2026-11-28") // 150 days later, dated before the window
	system := entry("system", "2026-07-02", "office", "bank", 411)
	system.Posted = cd("2026-11-28")
	longAgo := byHand(entry("long-ago", "2026-07-03", "office", "bank", 412))
	longAgo.Posted = cd("2026-07-03") // entered then: not this window's business
	undated := byHand(entry("undated", "2026-07-04", "office", "bank", 413))
	undated.Posted = cd("0001-01-01")

	flags, summary := DetectAnomalies([]LedgerJournal{old, system, longAgo, undated}, ledgerFrom, ledgerToday)
	if len(flags) != 1 || flags[0].JournalID != "old" || flags[0].Reasons[0].Kind != AnomalyBackdated ||
		flags[0].Reasons[0].Detail != "Entered 150 days after the day it is dated." {
		t.Fatalf("flags = %+v, want the journal entered in the window for July", flags)
	}
	if summary.Journals != 1 || summary.Manual != 1 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestDetectAnomalies_AccountsThatHaveNotMetBefore(t *testing.T) {
	var journals []LedgerJournal
	// Rent is paid from the bank, and sales arrive in it, month after month.
	for month := 1; month <= 6; month++ {
		date := fmt.Sprintf("2026-%02d-05", month)
		journals = append(journals,
			entry(fmt.Sprintf("rent-%d", month), date, "rent", "bank", 1200+float64(month)),
			entry(fmt.Sprintf("sale-%d", month), date, "bank", "revenue", 5300+float64(month)),
		)
	}
	// By hand: rent is credited against revenue. Each account is well used;
	// the two have never been on opposite sides of one journal.
	odd := byHand(entry("odd", "2026-11-05", "revenue", "rent", 1210))
	// By hand, a pairing seen every month: nothing new.
	plain := byHand(entry("plain", "2026-11-06", "rent", "bank", 1207))
	// By hand, with an account nothing is known about: no judgement.
	fresh := byHand(entry("fresh", "2026-11-07", "rent", "new-account", 1206))
	// The same odd pairing written by the system is the system's business.
	system := entry("system", "2026-11-08", "revenue", "rent", 1204)

	flags, _ := DetectAnomalies(append(journals, odd, plain, fresh, system), ledgerFrom, ledgerToday)
	if len(flags) != 1 {
		t.Fatalf("flags = %+v, want only the hand-entered new pairing", flags)
	}
	reason := flagged(t, flags, "odd").Reasons[0]
	if reason.Kind != AnomalyPairing || reason.AccountID != "revenue" || reason.OtherAccountID != "rent" || reason.Severity != SeverityLow {
		t.Fatalf("reason = %+v", reason)
	}
}

func TestDetectAnomalies_DatesThatDoNotMatchWhenItWasEntered(t *testing.T) {
	back := byHand(entry("back", "2026-09-10", "office", "bank", 410))
	back.Posted = cd("2026-11-20") // 71 days later
	near := byHand(entry("near", "2026-10-25", "office", "bank", 410))
	near.Posted = cd("2026-11-20") // 26 days: a month-end catch-up
	ahead := byHand(entry("ahead", "2026-11-30", "office", "bank", 410))
	ahead.Posted = cd("2026-11-10") // dated 20 days after it was entered
	system := entry("system", "2026-09-10", "office", "bank", 412)
	system.Posted = cd("2026-11-20")
	unknown := byHand(entry("unknown", "2026-09-10", "office", "bank", 411))
	unknown.Posted = cd("2026-09-10")

	flags, _ := DetectAnomalies([]LedgerJournal{back, near, ahead, system, unknown}, ledgerFrom, ledgerToday)
	if len(flags) != 2 {
		t.Fatalf("flags = %+v, want the backdated and the postdated", flags)
	}
	if r := flagged(t, flags, "back").Reasons[0]; r.Kind != AnomalyBackdated || r.Severity != SeverityMedium ||
		r.Detail != "Entered 71 days after the day it is dated." {
		t.Fatalf("backdated = %+v", r)
	}
	if r := flagged(t, flags, "ahead").Reasons[0]; r.Kind != AnomalyPostdated || r.Detail != "Dated 20 days after the day it was entered." {
		t.Fatalf("postdated = %+v", r)
	}
}

func TestDetectAnomalies_ARoundSumAddsToACaseAndDoesNotMakeOne(t *testing.T) {
	// A round accrual entered by hand, nothing else odd: not put forward.
	accrual := byHand(entry("accrual", "2026-11-30", "expense", "accrued", 20000))
	// A round sum that is also dated two months back.
	both := byHand(entry("both", "2026-09-05", "expense", "accrued", 15000))
	both.Posted = cd("2026-11-25")
	small := byHand(entry("small", "2026-09-06", "expense", "accrued", 2000))
	small.Posted = cd("2026-11-25")

	flags, summary := DetectAnomalies([]LedgerJournal{accrual, both, small}, ledgerFrom, ledgerToday)
	if len(flags) != 2 || summary.ByKind[AnomalyRound] != 1 {
		t.Fatalf("flags = %+v, summary = %+v", flags, summary)
	}
	if got := kinds(flagged(t, flags, "both")); got != "backdated,round_amount" {
		t.Fatalf("both = %s", got)
	}
	// Two reasons outweigh one.
	if flags[0].JournalID != "both" || flags[0].Score != 3 || flags[0].Severity != SeverityMedium {
		t.Fatalf("first = %+v", flags[0])
	}
	if got := kinds(flagged(t, flags, "small")); got != "backdated" {
		t.Fatalf("2,000 is not a large round sum: %s", got)
	}
}

func TestDetectAnomalies_OnlyTheWindowIsJudged(t *testing.T) {
	old := byHand(entry("old", "2026-06-01", "office", "bank", 480))
	oldTwin := byHand(entry("old-twin", "2026-06-01", "office", "bank", 480))
	future := byHand(entry("future", "2026-12-20", "office", "bank", 480))
	flags, summary := DetectAnomalies([]LedgerJournal{old, oldTwin, future}, ledgerFrom, ledgerToday)
	if len(flags) != 0 || summary.Journals != 0 {
		t.Fatalf("flags = %+v, summary = %+v", flags, summary)
	}
	empty, none := DetectAnomalies(nil, ledgerFrom, ledgerToday)
	if empty == nil || len(empty) != 0 || none.ByKind == nil {
		t.Fatalf("empty = %v, %+v", empty, none)
	}
}

func TestLeadingDigit(t *testing.T) {
	for amount, want := range map[float64]int{
		1: 1, 9.99: 9, 10: 1, 1000: 1, 999.99: 9, 0.042: 4, 123456.78: 1, 0: 0, -5: 0, 80: 8,
		0.3: 3, 0.6: 6, 0.7: 7, 0.9999: 9, 2e9: 2, 5.0000001: 5,
	} {
		if got := leadingDigit(amount); got != want {
			t.Errorf("leadingDigit(%v) = %d, want %d", amount, got, want)
		}
	}
}

func TestBenfordOf(t *testing.T) {
	// Amounts spread evenly on the logarithmic scale follow Benford's law.
	var natural, capped []LedgerJournal
	for i := range 3000 {
		amount := math.Pow(10, 1+3*float64(i)/3000)
		natural = append(natural, entry(fmt.Sprintf("n%d", i), "2026-10-10", "office", "bank", math.Round(amount*100)/100))
		// Everything just under a 5,000 approval limit.
		capped = append(capped, entry(fmt.Sprintf("c%d", i), "2026-10-10", "office", "bank", 4000+float64(i%900)))
	}
	good := BenfordOf(natural, ledgerFrom, ledgerToday)
	if good == nil || good.Lines != 3000 || good.Conformity != BenfordClose || len(good.Digits) != 9 {
		t.Fatalf("natural amounts = %+v", good)
	}
	if good.Digits[0].Digit != 1 || good.Digits[0].Expected != 30.1 || math.Abs(good.Digits[0].Share-30.1) > 1 {
		t.Fatalf("digit 1 = %+v, want about 30.1%%", good.Digits[0])
	}
	bad := BenfordOf(capped, ledgerFrom, ledgerToday)
	if bad == nil || bad.Conformity != BenfordOff || bad.Digits[3].Share != 100 {
		t.Fatalf("amounts under a limit = %+v", bad)
	}
	// Too few amounts to say anything; reversals and other days do not count.
	if BenfordOf(natural[:900], ledgerFrom, ledgerToday) != nil {
		t.Fatal("900 amounts were tested: by chance alone they often miss the bands")
	}
	if BenfordOf(natural, cd("2026-11-01"), ledgerToday) != nil {
		t.Fatal("journals before the window were tested")
	}
}
