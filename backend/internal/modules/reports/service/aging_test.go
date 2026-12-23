package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// openItemsLookup serves finance's open items and records what was asked.
type openItemsLookup struct {
	plugincaps.FinanceLookupPort
	items []plugincaps.FinanceOpenItem
	side  string
	asOf  time.Time
	// activity is what was sent to each late payer and what they said.
	activity map[string]plugincaps.CollectionActivity
}

func (l *openItemsLookup) CollectionActivity(context.Context, string, string, []string) (map[string]plugincaps.CollectionActivity, error) {
	return l.activity, nil
}

func (l *openItemsLookup) OpenItems(_ context.Context, _, _, side string, asOf time.Time) ([]plugincaps.FinanceOpenItem, error) {
	l.side, l.asOf = side, asOf
	return l.items, nil
}

func agingService(lookup *openItemsLookup, company ...map[string]any) ReportService {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinanceLookup, lookup)
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	repo := newMockRepo()
	if len(company) > 0 {
		repo.seed("Company", company...)
	}
	return NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg}))
}

// The company's aging columns (Settings → Finance) decide the buckets; an
// item not yet due is "current".
func TestAgingUsesCompanyBuckets(t *testing.T) {
	now := time.Now().UTC()
	days := func(n int) time.Time { return now.AddDate(0, 0, -n) }
	lookup := &openItemsLookup{items: []plugincaps.FinanceOpenItem{
		{Kind: "invoice", Amount: 100, Date: days(5), DueDate: days(-10)},
		{Kind: "invoice", Amount: 200, Date: days(30), DueDate: days(10)},
		{Kind: "invoice", Amount: 300, Date: days(60), DueDate: days(20)},
		{Kind: "invoice", Amount: 400, Date: days(90), DueDate: days(60)},
	}}
	company := map[string]any{"id": "company-test", "currency": "EGP",
		"settings": map[string]any{"aging_buckets": []any{15.0, 45.0}}}
	res, err := agingService(lookup, company).GetARAgingReport(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"current": 100, "1-15": 200, "16-45": 300, "45+": 400}
	if len(res.Buckets) != len(want) {
		t.Fatalf("buckets = %v", res.Buckets)
	}
	for k, v := range want {
		if res.Buckets[k] != v {
			t.Errorf("bucket %s = %v, want %v", k, res.Buckets[k], v)
		}
	}
	if got := res.BucketOrder; len(got) != 4 || got[0] != "current" || got[3] != "45+" {
		t.Errorf("order = %v", got)
	}
}

// A 3-decimal base currency keeps its fils: buckets are not cut to 2 decimals.
func TestAgingRoundsToBaseCurrencyDecimals(t *testing.T) {
	now := time.Now().UTC()
	lookup := &openItemsLookup{items: []plugincaps.FinanceOpenItem{
		{Kind: "invoice", Amount: 10.125, Date: now, DueDate: now.AddDate(0, 0, -3)},
		{Kind: "invoice", Amount: 0.004, Date: now, DueDate: now.AddDate(0, 0, -3)},
	}}
	company := map[string]any{"id": "company-test", "currency": "KWD"}
	res, err := agingService(lookup, company).GetARAgingReport(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if res.Buckets["1-30"] != 10.129 || res.TotalOutstanding != 10.129 {
		t.Fatalf("1-30 = %v, total = %v, want 10.129", res.Buckets["1-30"], res.TotalOutstanding)
	}
}

// Invoices age by due date, credits (credit notes, unapplied payments) by
// their date, and both count toward the total.
func TestAgingBucketsFinanceOpenItems(t *testing.T) {
	now := time.Now().UTC()
	days := func(n int) time.Time { return now.AddDate(0, 0, -n) }
	lookup := &openItemsLookup{items: []plugincaps.FinanceOpenItem{
		{Kind: "invoice", Amount: 1000, Date: days(40), DueDate: days(10)},
		{Kind: "invoice", Amount: 2000, Date: days(60), DueDate: days(45)},
		{Kind: "invoice", Amount: 400, Date: days(100), DueDate: days(75)},
		{Kind: "invoice", Amount: 3000, Date: days(130), DueDate: days(100)},
		{Kind: "payment", Amount: -250, Date: days(5), DueDate: days(5)},
		{Kind: "invoice", Type: "credit_note", Amount: -100, Date: days(50), DueDate: days(1)},
	}}
	res, err := agingService(lookup).GetARAgingReport(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if lookup.side != plugincaps.SubledgerReceivable {
		t.Fatalf("side = %q", lookup.side)
	}
	want := map[string]float64{"current": 0, "1-30": 750, "31-60": 1900, "61-90": 400, "90+": 3000}
	for k, v := range want {
		if res.Buckets[k] != v {
			t.Errorf("bucket %s = %v, want %v", k, res.Buckets[k], v)
		}
	}
	if res.TotalOutstanding != 6050 {
		t.Errorf("total = %v, want 6050", res.TotalOutstanding)
	}
}

// A past report date is passed to finance as the end of that day; the
// payables report asks for the payables side.
func TestAgingAsOfAndSide(t *testing.T) {
	lookup := &openItemsLookup{}
	req := defaultParams()
	req.DateTo = "2024-01-31"
	if _, err := agingService(lookup).GetAPAgingReport(testCtx(), req); err != nil {
		t.Fatal(err)
	}
	if lookup.side != plugincaps.SubledgerPayable {
		t.Fatalf("side = %q", lookup.side)
	}
	if got := lookup.asOf.UTC().Format("2006-01-02"); got != "2024-01-31" {
		t.Fatalf("as of %s, want the end of 2024-01-31", lookup.asOf)
	}
}
