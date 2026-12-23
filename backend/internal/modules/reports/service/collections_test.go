package service

import (
	"context"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/collections"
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
	if lookup.side != plugincaps.SubledgerReceivable || got.AsOf != today.Format(time.DateOnly) || got.Policy != collections.DefaultPolicy() || got.Truncated {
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
	if big.Name != "Cairo Bakery" || big.Email != "ap@bakery.example" || !big.OverCreditLimit || big.Stage != collections.StageSecondNotice ||
		big.Overdue != 5000 || big.NotYetDue != 2000 || len(big.Invoices) != 1 || big.Invoices[0].Number != "INV-1" {
		t.Fatalf("big = %+v", big)
	}
	if old := got.Accounts[1]; old.Name != "Nile Cafe" || old.OverCreditLimit || old.Stage != collections.StageEscalate || old.Phone != "+201000000003" {
		t.Fatalf("old = %+v", old)
	}
	// A customer deleted since keeps their figures without a name.
	if gone := got.Accounts[2]; gone.Name != "" || gone.Overdue != 80 || gone.Stage != collections.StageReminder {
		t.Fatalf("gone = %+v", gone)
	}

	// The limit cuts the list, not the summary; a stricter policy moves stages.
	strict, err := svc.GetCollectionsWorklist(testCtx(), CollectionsRequest{
		Limit:  1,
		Policy: &collections.Policy{ReminderDays: 1, SecondNoticeDays: 7, FinalNoticeDays: 15, EscalateDays: 60},
	})
	if err != nil || len(strict.Accounts) != 1 || !strict.Truncated || strict.Accounts[0].Stage != collections.StageFinalNotice || strict.Summary.OverdueAccounts != 3 {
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
		"a stage at day zero": {Policy: &collections.Policy{ReminderDays: 0, SecondNoticeDays: 15, FinalNoticeDays: 45, EscalateDays: 90}},
		"stages out of order": {Policy: &collections.Policy{ReminderDays: 1, SecondNoticeDays: 45, FinalNoticeDays: 45, EscalateDays: 90}},
		"a stage past a year": {Policy: &collections.Policy{ReminderDays: 1, SecondNoticeDays: 15, FinalNoticeDays: 45, EscalateDays: 366}},
	} {
		if _, err := svc.GetCollectionsWorklist(testCtx(), req); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}

// The worklist follows the days the company saved and says when each customer
// was last written to and what they said.
func TestGetCollectionsWorklist_CompanyPolicyAndLastContact(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinanceLookup, &openItemsLookup{
		items: []plugincaps.FinanceOpenItem{
			{Kind: "invoice", ID: "i1", Number: "INV-1", PartyID: "a", Amount: 500, Date: today.AddDate(0, 0, -40), DueDate: today.AddDate(0, 0, -10)},
			{Kind: "invoice", ID: "i2", Number: "INV-2", PartyID: "b", Amount: 90, Date: today.AddDate(0, 0, -40), DueDate: today.AddDate(0, 0, -10)},
		},
		activity: map[string]plugincaps.CollectionActivity{"a": {
			Notice:  &plugincaps.CollectionNotice{Stage: collections.StageReminder, At: today},
			Contact: &plugincaps.CollectionContact{CustomerID: "a", Outcome: plugincaps.CollectionPromised, PromisedDate: "2030-01-01"},
		}},
	})
	repo := newMockRepo()
	repo.seed("Company", map[string]any{"id": "company-test", "currency": "EGP"})
	for key, value := range map[string]string{"automatic_reminders": "true", "reminder_days": "2", "second_notice_days": "9"} {
		repo.seed("SystemSetting", map[string]any{"id": key, "company_id": "company-test", "category": "collections", "setting_key": key, "setting_value": value})
	}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg}))
	svc.(*DefaultReportService).authz = authztest.RealAuthorizationPort()
	got, err := svc.GetCollectionsWorklist(testCtx(), CollectionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Automatic || got.Policy.ReminderDays != 2 || got.Policy.SecondNoticeDays != 9 || got.Accounts[0].Stage != collections.StageSecondNotice {
		t.Fatalf("under the company's days = %+v", got)
	}
	if a := got.Accounts[0]; a.LastNotice == nil || a.LastContact == nil || a.LastContact.PromisedDate != "2030-01-01" {
		t.Fatalf("a's last contact = %+v", a)
	}
	if b := got.Accounts[1]; b.LastNotice != nil || b.LastContact != nil {
		t.Fatalf("b was never written to: %+v", b)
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
