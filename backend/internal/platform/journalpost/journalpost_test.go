package journalpost

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type fakePort struct {
	posted   []plugincaps.JournalRequest
	reversed []plugincaps.JournalReversal
}

func (f *fakePort) PostOrQueue(_ context.Context, req plugincaps.JournalRequest) (plugincaps.JournalRequestOutcome, error) {
	f.posted = append(f.posted, req)
	return plugincaps.JournalRequestOutcome{Posted: true, JournalID: "j1"}, nil
}
func (f *fakePort) ReverseOrCancel(_ context.Context, rev plugincaps.JournalReversal) (plugincaps.JournalRequestOutcome, error) {
	f.reversed = append(f.reversed, rev)
	return plugincaps.JournalRequestOutcome{Cancelled: true}, nil
}
func (f *fakePort) ListRequests(context.Context, []string, string, int, int) ([]plugincaps.JournalRequestRecord, int64, error) {
	return nil, 0, nil
}
func (f *fakePort) RetryPending(context.Context, []string, int) (int, int, error) { return 0, 0, nil }

type fakeOutbox struct{ events []events.Event }

func (o *fakeOutbox) Enqueue(_ context.Context, ev events.Event) error {
	o.events = append(o.events, ev)
	return nil
}

func request() plugincaps.JournalRequest {
	return plugincaps.JournalRequest{SourceType: "sale", SourceID: "s1", SourceNumber: "INV-1",
		Entry: plugincaps.JournalEntryRequest{CompanyID: "c1", DedupeKey: "sale:s1",
			Lines: []plugincaps.JournalLine{{AccountID: "1000", Debit: 5}, {AccountID: "4000", Credit: 5}}}}
}

func TestSubmitUsesFinanceWhenItResolves(t *testing.T) {
	port := &fakePort{}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapJournalRequests, port)
	outbox := &fakeOutbox{}
	out, err := Submit(context.Background(), reg, outbox, request())
	if err != nil || !out.Posted || len(port.posted) != 1 || len(outbox.events) != 0 {
		t.Fatalf("Submit = %+v %v; port %d outbox %d", out, err, len(port.posted), len(outbox.events))
	}
}

func TestSubmitDefersToTheOutboxWithoutFinance(t *testing.T) {
	outbox := &fakeOutbox{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	out, err := Submit(ctx, pluginkit.NewServiceRegistry(), outbox, request())
	if err != nil || !out.Pending || len(outbox.events) != 1 {
		t.Fatalf("Submit = %+v %v, %d events", out, err, len(outbox.events))
	}
	ev := outbox.events[0]
	if ev.Type != EventPostRequested || ev.TenantID != "t1" || ev.CompanyID != "c1" || ev.DedupKey != "finance.journal_post_requested:c1:sale:s1" {
		t.Fatalf("unexpected event %+v", ev)
	}
	back, err := DecodeRequest(ev)
	if err != nil || back.Entry.DedupeKey != "sale:s1" || len(back.Entry.Lines) != 2 || back.SourceNumber != "INV-1" {
		t.Fatalf("round trip lost the request: %+v %v", back, err)
	}

	rev := plugincaps.JournalReversal{DedupeKey: "sale:s1", ReversalKey: "sale_void:s1", CompanyID: "c1", SourceType: "sale_void", SourceID: "s1"}
	if _, err := Reverse(ctx, nil, outbox, rev); err != nil {
		t.Fatal(err)
	}
	gotRev, err := DecodeReversal(outbox.events[1])
	if err != nil || gotRev.ReversalKey != "sale_void:s1" {
		t.Fatalf("reversal round trip: %+v %v", gotRev, err)
	}
	if _, err := DecodeReversal(ev); err == nil {
		t.Fatal("a post event is not a reversal")
	}
}

func TestSubmitRefusesWhatFinanceWouldRefuse(t *testing.T) {
	req := request()
	req.Entry.DedupeKey = " "
	if _, err := Submit(context.Background(), nil, &fakeOutbox{}, req); err == nil {
		t.Fatal("a request without a dedupe key must be refused")
	}
	if _, err := Submit(context.Background(), nil, nil, request()); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("no finance and no outbox must be ErrNoRoute, got %v", err)
	}
	if _, err := Reverse(context.Background(), nil, &fakeOutbox{}, plugincaps.JournalReversal{DedupeKey: "k"}); err == nil {
		t.Fatal("a reversal without its own key must be refused")
	}
}

func TestDeferredRequestsAreKeyedPerCompanyAndDatedNow(t *testing.T) {
	outbox := &fakeOutbox{}
	before := time.Now().UTC()
	for _, company := range []string{"a", "b"} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: company})
		req := request()
		req.Entry.CompanyID, req.Entry.DedupeKey = "", "store-credit-goodwill:gw-1001"
		if _, err := Submit(ctx, nil, outbox, req); err != nil {
			t.Fatal(err)
		}
	}
	if len(outbox.events) != 2 || outbox.events[0].DedupKey == outbox.events[1].DedupKey {
		t.Fatalf("two companies' requests under one key must both be kept: %+v", outbox.events)
	}
	got, err := DecodeRequest(outbox.events[0])
	if err != nil || got.Entry.CompanyID != "a" || got.Entry.Date.Before(before) {
		t.Fatalf("deferred request %+v %v: want company a, dated when submitted", got.Entry, err)
	}
}
