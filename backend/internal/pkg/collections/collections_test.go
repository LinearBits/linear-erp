package collections

import (
	"testing"
	"time"
)

func cd(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

var collectToday = cd("2026-12-01")

func doc(id, party, due string, amount float64) Doc {
	return Doc{ID: id, Number: "INV-" + id, PartyID: party, Date: cd("2026-06-01"), Due: cd(due), Amount: amount}
}

func account(t *testing.T, accounts []Account, party string) Account {
	t.Helper()
	for _, a := range accounts {
		if a.PartyID == party {
			return a
		}
	}
	t.Fatalf("no account for %q among %d", party, len(accounts))
	return Account{}
}

func TestCollectionPolicyStages(t *testing.T) {
	p := DefaultPolicy()
	for days, want := range map[int]string{
		-5: StageCurrent, 0: StageCurrent, 1: StageReminder, 14: StageReminder,
		15: StageSecondNotice, 44: StageSecondNotice, 45: StageFinalNotice, 89: StageFinalNotice,
		90: StageEscalate, 400: StageEscalate,
	} {
		if got := p.Stage(days); got != want {
			t.Errorf("stage(%d days) = %s, want %s", days, got, want)
		}
	}
}

func TestBuildCollections(t *testing.T) {
	docs := []Doc{
		// big: 5,000 overdue by 20 days, and 2,000 not yet due.
		doc("b1", "big", "2026-11-11", 5000),
		doc("b2", "big", "2026-12-20", 2000),
		// old: 300 overdue by 120 days.
		doc("o1", "old", "2026-08-03", 300),
		// ontime: nothing past due (due today is not overdue).
		doc("t1", "ontime", "2026-12-01", 800),
		// covered: a credit note pays the old invoice off; the new one is due later.
		doc("c1", "covered", "2026-10-01", 400),
		doc("c2", "covered", "2026-12-15", 600),
		{ID: "c-credit", PartyID: "covered", Date: cd("2026-11-01"), Amount: -450},
		// prepaid: more credit than debt; not a receivable at all.
		doc("p1", "prepaid", "2026-10-01", 100),
		{ID: "p-credit", PartyID: "prepaid", Date: cd("2026-11-01"), Amount: -250},
		// Not counted: a credit that names nobody, and a document for nothing.
		{ID: "x", PartyID: "", Due: cd("2026-01-01"), Amount: -999},
		doc("z", "zero", "2026-01-01", 0),
	}
	worklist, summary := Build(docs, collectToday, DefaultPolicy(), 0, 2)

	// Only accounts with something past due are chased: the money that has
	// waited longest first (5,000 × 20 days before 300 × 120).
	if len(worklist) != 2 || worklist[0].PartyID != "big" || worklist[1].PartyID != "old" {
		t.Fatalf("worklist = %+v", worklist)
	}
	big := account(t, worklist, "big")
	if big.Outstanding != 7000 || big.Overdue != 5000 || big.NotYetDue != 2000 || big.DaysOverdue != 20 ||
		big.OldestDue != "2026-11-11" || big.OverdueDocs != 1 || big.OpenDocs != 2 || big.Stage != StageSecondNotice || big.Weight != 100000 {
		t.Fatalf("big = %+v", big)
	}
	if len(big.Invoices) != 1 || big.Invoices[0] != (OverdueDoc{ID: "b1", Number: "INV-b1", Due: "2026-11-11", DaysOverdue: 20, Amount: 5000}) {
		t.Fatalf("big invoices = %+v", big.Invoices)
	}
	if old := account(t, worklist, "old"); old.Stage != StageEscalate || old.DaysOverdue != 120 || old.Weight != 36000 {
		t.Fatalf("old = %+v", old)
	}

	// The summary covers every account that owes: big 7,000, old 300, ontime
	// 800 and covered 550 (the 450 credit paid the old invoice and 50 of the
	// new one). The prepaid customer owes nothing.
	if summary.Accounts != 4 || summary.OverdueAccounts != 2 || summary.Outstanding != 8650 || summary.Overdue != 5300 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.OverdueShare != 61.3 || summary.AverageDaysOverdue != 25.7 {
		t.Fatalf("overdue share %v, average days %v; want 61.3 and (100000+36000)/5300 = 25.7", summary.OverdueShare, summary.AverageDaysOverdue)
	}
	want := map[string]StageTotal{
		StageCurrent:      {Stage: StageCurrent, Accounts: 2},
		StageGrace:        {Stage: StageGrace},
		StageReminder:     {Stage: StageReminder},
		StageSecondNotice: {Stage: StageSecondNotice, Accounts: 1, Overdue: 5000},
		StageFinalNotice:  {Stage: StageFinalNotice},
		StageEscalate:     {Stage: StageEscalate, Accounts: 1, Overdue: 300},
	}
	if len(summary.Stages) != len(Stages) {
		t.Fatalf("stages = %+v", summary.Stages)
	}
	for i, stage := range summary.Stages {
		if stage.Stage != Stages[i] || stage != want[stage.Stage] {
			t.Fatalf("stage %d = %+v, want %+v", i, stage, want[stage.Stage])
		}
	}
}

func TestBuildCollectionsCreditsComeOffTheOldestInvoice(t *testing.T) {
	docs := []Doc{
		doc("a", "c", "2026-09-01", 300),                                // 91 days overdue
		doc("b", "c", "2026-10-17", 500),                                // 45 days overdue
		doc("d", "c", "2026-11-25", 200),                                // 6 days overdue
		{ID: "pay", PartyID: "c", Date: cd("2026-11-20"), Amount: -400}, // an unapplied payment
	}
	worklist, summary := Build(docs, collectToday, DefaultPolicy(), 0, 2)
	c := account(t, worklist, "c")
	// 400 clears the oldest (300) and 100 of the next: the oldest still to
	// collect is the 17 October one, 45 days ago, for 400.
	if c.Credits != 400 || c.Outstanding != 600 || c.Overdue != 600 || c.DaysOverdue != 45 || c.OldestDue != "2026-10-17" ||
		c.Stage != StageFinalNotice || c.OverdueDocs != 2 || c.OpenDocs != 2 {
		t.Fatalf("account = %+v", c)
	}
	if len(c.Invoices) != 2 || c.Invoices[0].ID != "b" || c.Invoices[0].Amount != 400 || c.Invoices[1].ID != "d" || c.Invoices[1].Amount != 200 {
		t.Fatalf("invoices = %+v", c.Invoices)
	}
	if c.Weight != 400*45+200*6 || summary.Overdue != 600 {
		t.Fatalf("weight = %v, overdue = %v", c.Weight, summary.Overdue)
	}

	// The per-account cap lists the oldest only; the totals still count all.
	capped, _ := Build(docs, collectToday, DefaultPolicy(), 1, 2)
	if got := account(t, capped, "c"); len(got.Invoices) != 1 || got.Invoices[0].ID != "b" || got.OverdueDocs != 2 {
		t.Fatalf("capped = %+v", got)
	}
}

// A subtraction that should leave nothing can leave a sliver of a cent:
// 0.1 + 0.2 of credit against 0.3 owed. The invoice is paid, not overdue.
func TestBuildCollectionsCreditThatCoversAnInvoiceLeavesNothingToChase(t *testing.T) {
	docs := []Doc{
		doc("inv", "c", "2026-09-01", 0.3),
		{ID: "cr1", PartyID: "c", Date: cd("2026-10-01"), Amount: -0.1},
		{ID: "cr2", PartyID: "c", Date: cd("2026-10-02"), Amount: -0.2},
		doc("next", "c", "2026-12-20", 75),
	}
	worklist, summary := Build(docs, collectToday, DefaultPolicy(), 0, 2)
	if len(worklist) != 0 {
		t.Fatalf("worklist = %+v, want nobody to chase", worklist)
	}
	if summary.Overdue != 0 || summary.OverdueAccounts != 0 || summary.Outstanding != 75 || summary.Accounts != 1 {
		t.Fatalf("summary = %+v, want 75 outstanding and nothing overdue", summary)
	}
}

// A policy that waits a week before it reminds: an invoice three days late
// is overdue, and says it is waiting, not that nothing is due.
func TestBuildCollectionsNamesTheDaysBeforeTheFirstReminder(t *testing.T) {
	patient := Policy{ReminderDays: 7, SecondNoticeDays: 21, FinalNoticeDays: 45, EscalateDays: 90}
	docs := []Doc{doc("late", "c", "2026-11-28", 120), doc("later", "d", "2026-11-20", 80)}
	worklist, summary := Build(docs, collectToday, patient, 0, 2)
	if got := account(t, worklist, "c"); got.Stage != StageGrace || got.DaysOverdue != 3 || got.Overdue != 120 {
		t.Fatalf("three days late = %+v, want the grace stage", got)
	}
	if got := account(t, worklist, "d"); got.Stage != StageReminder {
		t.Fatalf("eleven days late = %+v, want a reminder", got)
	}
	for _, stage := range summary.Stages {
		if stage.Stage == StageCurrent && (stage.Accounts != 0 || stage.Overdue != 0) {
			t.Fatalf("overdue money is counted as not due: %+v", stage)
		}
		if stage.Stage == StageGrace && (stage.Accounts != 1 || stage.Overdue != 120) {
			t.Fatalf("grace = %+v", stage)
		}
	}
}

// An invoice that names no customer is still money owed.
func TestBuildCollectionsKeepsInvoicesWithNoCustomer(t *testing.T) {
	docs := []Doc{
		{ID: "walk-1", Number: "INV-1", Date: cd("2026-10-01"), Due: cd("2026-10-31"), Amount: 200},
		{ID: "walk-2", Number: "INV-2", Date: cd("2026-11-25"), Due: cd("2026-12-25"), Amount: 50},
		{ID: "loose", Date: cd("2026-11-01"), Amount: -500},
	}
	worklist, summary := Build(docs, collectToday, DefaultPolicy(), 0, 2)
	unnamed := account(t, worklist, "")
	if unnamed.Overdue != 200 || unnamed.NotYetDue != 50 || unnamed.Outstanding != 250 || unnamed.Credits != 0 || unnamed.OverdueDocs != 1 {
		t.Fatalf("invoices with no customer = %+v; a credit that names nobody pays none of them", unnamed)
	}
	if summary.Outstanding != 250 || summary.Overdue != 200 || summary.Accounts != 1 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestBuildCollectionsEdges(t *testing.T) {
	// An invoice with no due day falls due on its own date.
	undated := []Doc{{ID: "u", Number: "INV-u", PartyID: "c", Date: cd("2026-11-21"), Amount: 50.005}}
	worklist, summary := Build(undated, collectToday, DefaultPolicy(), 0, 2)
	if len(worklist) != 1 || worklist[0].DaysOverdue != 10 || worklist[0].Stage != StageReminder || worklist[0].Overdue != 50.01 {
		t.Fatalf("undated = %+v", worklist)
	}
	if summary.Overdue != 50.01 || summary.OverdueShare != 100 {
		t.Fatalf("summary = %+v", summary)
	}

	// A stricter policy moves the same debt up a stage.
	strict := Policy{ReminderDays: 1, SecondNoticeDays: 7, FinalNoticeDays: 30, EscalateDays: 60}
	if got, _ := Build(undated, collectToday, strict, 0, 2); got[0].Stage != StageSecondNotice {
		t.Fatalf("strict policy stage = %s", got[0].Stage)
	}

	empty, none := Build(nil, collectToday, DefaultPolicy(), 0, 2)
	if empty == nil || len(empty) != 0 || none.Accounts != 0 || len(none.Stages) != len(Stages) || none.OverdueShare != 0 {
		t.Fatalf("empty = %v, %+v", empty, none)
	}
}
