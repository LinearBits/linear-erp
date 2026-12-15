package service

import (
	"context"
	"maps"
	"net/http"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func cd(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

var collectToday = cd("2026-12-01")

func doc(id, party, due string, amount float64) OpenDoc {
	return OpenDoc{ID: id, Number: "INV-" + id, PartyID: party, Date: cd("2026-06-01"), Due: cd(due), Amount: amount}
}

func account(t *testing.T, accounts []CollectionAccount, party string) CollectionAccount {
	t.Helper()
	for _, a := range accounts {
		if a.PartyID == party {
			return a
		}
	}
	t.Fatalf("no account for %q among %d", party, len(accounts))
	return CollectionAccount{}
}

func TestCollectionPolicyStages(t *testing.T) {
	p := DefaultCollectionPolicy()
	for days, want := range map[int]string{
		-5: StageCurrent, 0: StageCurrent, 1: StageReminder, 14: StageReminder,
		15: StageSecondNotice, 44: StageSecondNotice, 45: StageFinalNotice, 89: StageFinalNotice,
		90: StageEscalate, 400: StageEscalate,
	} {
		if got := p.stage(days); got != want {
			t.Errorf("stage(%d days) = %s, want %s", days, got, want)
		}
	}
}

func TestBuildCollections(t *testing.T) {
	docs := []OpenDoc{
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
	worklist, summary := BuildCollections(docs, collectToday, DefaultCollectionPolicy(), 0, 2)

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
	if len(summary.Stages) != len(CollectionStages) {
		t.Fatalf("stages = %+v", summary.Stages)
	}
	for i, stage := range summary.Stages {
		if stage.Stage != CollectionStages[i] || stage != want[stage.Stage] {
			t.Fatalf("stage %d = %+v, want %+v", i, stage, want[stage.Stage])
		}
	}
}

func TestBuildCollectionsCreditsComeOffTheOldestInvoice(t *testing.T) {
	docs := []OpenDoc{
		doc("a", "c", "2026-09-01", 300),                                // 91 days overdue
		doc("b", "c", "2026-10-17", 500),                                // 45 days overdue
		doc("d", "c", "2026-11-25", 200),                                // 6 days overdue
		{ID: "pay", PartyID: "c", Date: cd("2026-11-20"), Amount: -400}, // an unapplied payment
	}
	worklist, summary := BuildCollections(docs, collectToday, DefaultCollectionPolicy(), 0, 2)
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
	capped, _ := BuildCollections(docs, collectToday, DefaultCollectionPolicy(), 1, 2)
	if got := account(t, capped, "c"); len(got.Invoices) != 1 || got.Invoices[0].ID != "b" || got.OverdueDocs != 2 {
		t.Fatalf("capped = %+v", got)
	}
}

// A subtraction that should leave nothing can leave a sliver of a cent:
// 0.1 + 0.2 of credit against 0.3 owed. The invoice is paid, not overdue.
func TestBuildCollectionsCreditThatCoversAnInvoiceLeavesNothingToChase(t *testing.T) {
	docs := []OpenDoc{
		doc("inv", "c", "2026-09-01", 0.3),
		{ID: "cr1", PartyID: "c", Date: cd("2026-10-01"), Amount: -0.1},
		{ID: "cr2", PartyID: "c", Date: cd("2026-10-02"), Amount: -0.2},
		doc("next", "c", "2026-12-20", 75),
	}
	worklist, summary := BuildCollections(docs, collectToday, DefaultCollectionPolicy(), 0, 2)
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
	patient := CollectionPolicy{ReminderDays: 7, SecondNoticeDays: 21, FinalNoticeDays: 45, EscalateDays: 90}
	docs := []OpenDoc{doc("late", "c", "2026-11-28", 120), doc("later", "d", "2026-11-20", 80)}
	worklist, summary := BuildCollections(docs, collectToday, patient, 0, 2)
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
	docs := []OpenDoc{
		{ID: "walk-1", Number: "INV-1", Date: cd("2026-10-01"), Due: cd("2026-10-31"), Amount: 200},
		{ID: "walk-2", Number: "INV-2", Date: cd("2026-11-25"), Due: cd("2026-12-25"), Amount: 50},
		{ID: "loose", Date: cd("2026-11-01"), Amount: -500},
	}
	worklist, summary := BuildCollections(docs, collectToday, DefaultCollectionPolicy(), 0, 2)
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
	undated := []OpenDoc{{ID: "u", Number: "INV-u", PartyID: "c", Date: cd("2026-11-21"), Amount: 50.005}}
	worklist, summary := BuildCollections(undated, collectToday, DefaultCollectionPolicy(), 0, 2)
	if len(worklist) != 1 || worklist[0].DaysOverdue != 10 || worklist[0].Stage != StageReminder || worklist[0].Overdue != 50.01 {
		t.Fatalf("undated = %+v", worklist)
	}
	if summary.Overdue != 50.01 || summary.OverdueShare != 100 {
		t.Fatalf("summary = %+v", summary)
	}

	// A stricter policy moves the same debt up a stage.
	strict := CollectionPolicy{ReminderDays: 1, SecondNoticeDays: 7, FinalNoticeDays: 30, EscalateDays: 60}
	if got, _ := BuildCollections(undated, collectToday, strict, 0, 2); got[0].Stage != StageSecondNotice {
		t.Fatalf("strict policy stage = %s", got[0].Stage)
	}

	empty, none := BuildCollections(nil, collectToday, DefaultCollectionPolicy(), 0, 2)
	if empty == nil || len(empty) != 0 || none.Accounts != 0 || len(none.Stages) != len(CollectionStages) || none.OverdueShare != 0 {
		t.Fatalf("empty = %v, %+v", empty, none)
	}
}

// customerDirectory serves the customers module's lookup.
type customerDirectory struct {
	plugincaps.CustomerLookupPort
	people map[string]*plugincaps.CustomerInfo
}

func (d customerDirectory) GetCustomer(_ context.Context, id string) (*plugincaps.CustomerInfo, error) {
	if info, ok := d.people[id]; ok {
		return info, nil
	}
	return nil, apperr.NotFound("Customer", id)
}

func collectionsService(items []plugincaps.FinanceOpenItem, directory *customerDirectory) (ReportService, *openItemsLookup) {
	lookup := &openItemsLookup{items: items}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinanceLookup, lookup)
	if directory != nil {
		reg.Register(plugincaps.CapCustomerLookup, plugincaps.CustomerLookupPort(*directory))
	}
	repo := newMockRepo()
	repo.seed("Company", map[string]any{"id": "company-test", "currency": "EGP"})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg}))
	svc.(*DefaultReportService).authz = authztest.RealAuthorizationPort()
	return svc, lookup
}

func TestGetCollectionsWorklist(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	ago := func(n int) time.Time { return today.AddDate(0, 0, -n) }
	items := []plugincaps.FinanceOpenItem{
		{Kind: "invoice", ID: "i1", Number: "INV-1", PartyID: "big", Amount: 5000, Date: ago(50), DueDate: ago(20)},
		{Kind: "invoice", ID: "i2", Number: "INV-2", PartyID: "big", Amount: 2000, Date: ago(5), DueDate: ago(-25)},
		{Kind: "invoice", ID: "i3", Number: "INV-3", PartyID: "old", Amount: 300, Date: ago(150), DueDate: ago(120)},
		{Kind: "invoice", ID: "i4", Number: "INV-4", PartyID: "gone", Amount: 80, Date: ago(40), DueDate: ago(10)},
		{Kind: "invoice", ID: "i5", Number: "INV-5", PartyID: "ontime", Amount: 800, Date: ago(3), DueDate: ago(-27)},
	}
	directory := &customerDirectory{people: map[string]*plugincaps.CustomerInfo{
		"big": {CustomerID: "big", Name: "Cairo Bakery", Email: "ap@bakery.example", AllowCredit: true, CreditLimit: 6000, CreditUsed: 7000},
		"old": {CustomerID: "old", Name: "Nile Cafe", Phone: "+201000000003", AllowCredit: true, CreditLimit: 1000, CreditUsed: 300},
	}}
	svc, lookup := collectionsService(items, directory)

	got, err := svc.GetCollectionsWorklist(testCtx(), CollectionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if lookup.side != plugincaps.SubledgerReceivable || got.AsOf != today.Format(time.DateOnly) || got.Policy != DefaultCollectionPolicy() || got.Truncated {
		t.Fatalf("worklist read %q as of %s under %+v", lookup.side, got.AsOf, got.Policy)
	}
	if got.Summary.Accounts != 4 || got.Summary.OverdueAccounts != 3 || got.Summary.Outstanding != 8180 || got.Summary.Overdue != 5380 {
		t.Fatalf("summary = %+v", got.Summary)
	}
	// 5,000 × 20 days, then 300 × 120, then 80 × 10.
	if len(got.Accounts) != 3 || got.Accounts[0].PartyID != "big" || got.Accounts[1].PartyID != "old" || got.Accounts[2].PartyID != "gone" {
		t.Fatalf("accounts = %+v", got.Accounts)
	}
	big := got.Accounts[0]
	if big.Name != "Cairo Bakery" || big.Email != "ap@bakery.example" || !big.OverCreditLimit || big.Stage != StageSecondNotice ||
		big.Overdue != 5000 || big.NotYetDue != 2000 || len(big.Invoices) != 1 || big.Invoices[0].Number != "INV-1" {
		t.Fatalf("big = %+v", big)
	}
	if old := got.Accounts[1]; old.Name != "Nile Cafe" || old.OverCreditLimit || old.Stage != StageEscalate || old.Phone != "+201000000003" {
		t.Fatalf("old = %+v", old)
	}
	// A customer deleted since keeps their figures without a name.
	if gone := got.Accounts[2]; gone.Name != "" || gone.Overdue != 80 || gone.Stage != StageReminder {
		t.Fatalf("gone = %+v", gone)
	}

	// The limit cuts the list, not the summary; a stricter policy moves stages.
	strict, err := svc.GetCollectionsWorklist(testCtx(), CollectionsRequest{
		Limit:  1,
		Policy: &CollectionPolicy{ReminderDays: 1, SecondNoticeDays: 7, FinalNoticeDays: 15, EscalateDays: 60},
	})
	if err != nil || len(strict.Accounts) != 1 || !strict.Truncated || strict.Accounts[0].Stage != StageFinalNotice || strict.Summary.OverdueAccounts != 3 {
		t.Fatalf("strict = %+v, %v", strict, err)
	}

	// Without the customers module the worklist still ranks, unnamed.
	bare, _ := collectionsService(items, nil)
	unnamed, err := bare.GetCollectionsWorklist(testCtx(), CollectionsRequest{})
	if err != nil || len(unnamed.Accounts) != 3 || unnamed.Accounts[0].Name != "" || unnamed.Accounts[0].OverCreditLimit {
		t.Fatalf("without customers = %+v, %v", unnamed, err)
	}

	for name, req := range map[string]CollectionsRequest{
		"too many accounts":   {Limit: 201},
		"a negative limit":    {Limit: -1},
		"a stage at day zero": {Policy: &CollectionPolicy{ReminderDays: 0, SecondNoticeDays: 15, FinalNoticeDays: 45, EscalateDays: 90}},
		"stages out of order": {Policy: &CollectionPolicy{ReminderDays: 1, SecondNoticeDays: 45, FinalNoticeDays: 45, EscalateDays: 90}},
		"a stage past a year": {Policy: &CollectionPolicy{ReminderDays: 1, SecondNoticeDays: 15, FinalNoticeDays: 45, EscalateDays: 366}},
	} {
		if _, err := svc.GetCollectionsWorklist(testCtx(), req); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}

// customerReadAuthz grants customer:view when customers is set, and strips
// the Customer fields in hidden from what the role reads.
type customerReadAuthz struct {
	authztest.DenyAll
	customers bool
	hidden    []string
}

func (a customerReadAuthz) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "customer" && !a.customers {
		return apperr.Forbidden("no customer view")
	}
	return nil
}

func (a customerReadAuthz) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := maps.Clone(item)
	for _, field := range a.hidden {
		delete(out, field)
	}
	return out
}

// The worklist names a customer only to a caller who may read customers, and
// leaves out what their role may not read of one.
func TestGetCollectionsWorklist_NamesOnlyCustomersTheCallerReads(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	items := []plugincaps.FinanceOpenItem{
		{Kind: "invoice", ID: "i1", Number: "INV-1", PartyID: "big", Amount: 5000, Date: today.AddDate(0, 0, -50), DueDate: today.AddDate(0, 0, -20)},
	}
	directory := &customerDirectory{people: map[string]*plugincaps.CustomerInfo{
		"big": {CustomerID: "big", Name: "Cairo Bakery", Email: "ap@bakery.example", Phone: "+20100", AllowCredit: true, CreditLimit: 6000, CreditUsed: 7000},
	}}
	svc, _ := collectionsService(items, directory)
	reports := svc.(*DefaultReportService)

	reports.authz = customerReadAuthz{}
	got, err := svc.GetCollectionsWorklist(testCtx(), CollectionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Accounts[0]; a.Name != "" || a.Email != "" || a.Phone != "" || a.OverCreditLimit || a.Overdue != 5000 {
		t.Fatalf("without customer:view = %+v, want the figures unnamed", a)
	}

	reports.authz = customerReadAuthz{customers: true, hidden: []string{"phone", "credit_limit"}}
	got, err = svc.GetCollectionsWorklist(testCtx(), CollectionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Accounts[0]; a.Name != "Cairo Bakery" || a.Email != "ap@bakery.example" || a.Phone != "" || a.OverCreditLimit {
		t.Fatalf("with phone and credit limit hidden = %+v", a)
	}
}
