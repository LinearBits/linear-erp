package service

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// dueInvoices is finance.documents over one subscription invoice due at an
// instant: it reads the due day by finance's whole-day rule (a UTC midnight
// that is not a local midnight is that UTC day) and records what it was asked.
type dueInvoices struct {
	plugincaps.FinanceDocumentsPort
	mu        sync.Mutex
	due       time.Time
	open      bool
	cutoffs   []string
	timezones []string
	refs      []plugincaps.SubscriptionInvoiceRef
	before    []time.Time
}

func (d *dueInvoices) SubscriptionHasOverdueInvoice(_ context.Context, _, _, _ string, cutoff time.Time, timezone string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cutoffs = append(d.cutoffs, cutoff.Format(time.DateOnly))
	d.timezones = append(d.timezones, timezone)
	if !d.open {
		return false, nil
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return false, err
	}
	utc, local := d.due.UTC(), d.due.In(loc)
	day := local.Format(time.DateOnly)
	if utc.Hour() == 0 && utc.Minute() == 0 && (local.Hour() != 0 || local.Minute() != 0) {
		day = utc.Format(time.DateOnly)
	}
	return day < cutoff.Format(time.DateOnly), nil
}

func (d *dueInvoices) SubscriptionsWithOpenInvoicesDueBefore(_ context.Context, before time.Time) ([]plugincaps.SubscriptionInvoiceRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.before = append(d.before, before)
	return d.refs, nil
}

func (d *dueInvoices) resolve(context.Context) (plugincaps.FinanceDocumentsPort, error) {
	return d, nil
}

func TestRenewalJob_OpenInvoiceRefsFromFinance(t *testing.T) {
	ctx := context.Background()
	horizon := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	finance := &dueInvoices{refs: []plugincaps.SubscriptionInvoiceRef{
		{TenantID: "t1", CompanyID: "c1", SubscriptionID: "s1"},
		{TenantID: "t2", CompanyID: "c2", SubscriptionID: "s2"},
	}}
	job := NewRenewalJob(nil, nil, nil, nil).WithInvoiceReads(finance.resolve)
	refs, err := job.openInvoiceRefs(ctx, horizon)
	if err != nil {
		t.Fatal(err)
	}
	want := openInvoiceRefs{tenants: []string{"t1", "t2"}, companies: []string{"c1", "c2"}, subscriptions: []string{"s1", "s2"}}
	if !reflect.DeepEqual(refs, want) || len(finance.before) != 1 || !finance.before[0].Equal(horizon) {
		t.Fatalf("refs = %+v (asked before %v), want %+v", refs, finance.before, want)
	}
}

func TestResolveDunningInputs(t *testing.T) {
	today := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	next := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	oldest := time.Date(2026, 11, 3, 14, 30, 0, 0, time.UTC)

	attempts, days := resolveDunningInputs(plugincaps.SubscriptionOverdueSummary{
		HasOverdue:    true,
		OverdueCount:  3,
		OldestDueDate: &oldest,
	}, next, today)
	if attempts != 3 || days != 45 {
		t.Fatalf("got attempts=%d days=%d, want 3 and 45", attempts, days)
	}

	fallbackAttempts, fallbackDays := resolveDunningInputs(plugincaps.SubscriptionOverdueSummary{
		HasOverdue: true,
	}, next, today)
	if fallbackAttempts != 1 || fallbackDays != 8 {
		t.Fatalf("fallback got attempts=%d days=%d, want 1 and 8", fallbackAttempts, fallbackDays)
	}
}

// Without finance no subscription has an open invoice: the scan and the
// overdue check go on with none instead of failing the run.
func TestRenewalJob_WithoutFinanceNoInvoices(t *testing.T) {
	ctx := context.Background()
	for name, job := range map[string]*RenewalJob{
		"unwired": NewRenewalJob(nil, nil, nil, nil),
		"unavailable": NewRenewalJob(nil, nil, nil, nil).WithInvoiceReads(func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
			return nil, plugincaps.ErrCapabilityUnavailable
		}),
	} {
		refs, err := job.openInvoiceRefs(ctx, time.Now())
		if err != nil || len(refs.tenants)+len(refs.companies)+len(refs.subscriptions) != 0 || refs.tenants == nil {
			t.Fatalf("%s: refs = %+v, %v; want empty arrays", name, refs, err)
		}
		if port, err := job.financeDocuments(ctx); err != nil || port != nil {
			t.Fatalf("%s: finance = %v, %v; want none", name, port, err)
		}
	}
	failing := NewRenewalJob(nil, nil, nil, nil).WithInvoiceReads(func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
		return nil, errors.New("boom")
	})
	if _, err := failing.openInvoiceRefs(ctx, time.Now()); err == nil {
		t.Fatal("a resolve failure must surface")
	}
}
