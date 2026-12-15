package journalpost

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type acceptingPost struct {
	plugincaps.FinancePostPort
	got []plugincaps.JournalEntryRequest
}

func (p *acceptingPost) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	p.got = append(p.got, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "j-1"}, nil
}

func tipPayout() plugincaps.JournalEntryRequest {
	return plugincaps.JournalEntryRequest{DedupeKey: "tip_payout:p1", ReferenceType: "tip_payout", ReferenceID: "p1",
		Lines: []plugincaps.JournalLine{{AccountID: "tips_payable", Debit: 3}, {AccountID: "cash", Credit: 3}}}
}

func TestDeferringPostIsFinancePostWhileFinanceResolves(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	fin := &acceptingPost{}
	reg.Register(plugincaps.CapFinancePost, fin)
	outbox := &fakeOutbox{}
	res, err := DeferringPost(reg, outbox).PostJournalEntry(context.Background(), tipPayout())
	if err != nil || res.EntryID != "j-1" || res.Deferred || len(fin.got) != 1 || len(outbox.events) != 0 {
		t.Fatalf("PostJournalEntry = %+v %v; finance %d outbox %d", res, err, len(fin.got), len(outbox.events))
	}
}

func TestDeferringPostDefersToTheOutboxWithoutFinance(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	outbox := &fakeOutbox{}
	res, err := DeferringPost(pluginkit.NewServiceRegistry(), outbox).PostJournalEntry(ctx, tipPayout())
	if err != nil || !res.Posted || !res.Deferred || res.EntryID != "" || len(outbox.events) != 1 {
		t.Fatalf("PostJournalEntry = %+v %v, %d events", res, err, len(outbox.events))
	}
	req, err := DecodeRequest(outbox.events[0])
	if err != nil || req.SourceType != "tip_payout" || req.SourceID != "p1" || req.Entry.CompanyID != "c1" || req.Entry.DedupeKey != "tip_payout:p1" {
		t.Fatalf("deferred request = %+v %v", req, err)
	}

	odd := tipPayout()
	odd.ReferenceType, odd.ReferenceID = "Gift Card!", ""
	if _, err := DeferringPost(pluginkit.NewServiceRegistry(), outbox).PostJournalEntry(ctx, odd); err != nil {
		t.Fatal(err)
	}
	if req, _ := DecodeRequest(outbox.events[1]); req.SourceType != "journal" || req.SourceID != "tip_payout:p1" {
		t.Fatalf("an unusable reference type is filed as a plain journal: %+v", req)
	}
}

func TestDeferringPostKeepsTheUnavailableErrorWhenItCannotDefer(t *testing.T) {
	if _, err := DeferringPost(pluginkit.NewServiceRegistry(), nil).PostJournalEntry(context.Background(), tipPayout()); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("without an outbox: %v", err)
	}
	keyless := tipPayout()
	keyless.DedupeKey = ""
	if _, err := DeferringPost(pluginkit.NewServiceRegistry(), &fakeOutbox{}).PostJournalEntry(context.Background(), keyless); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("without a dedupe key: %v", err)
	}
}
