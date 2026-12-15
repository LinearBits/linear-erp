package tips

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type recordedJournal struct {
	scope               tenant.Scope
	payoutID, journalID string
}

type fakeRecorder struct {
	calls []recordedJournal
	err   error
}

func (f *fakeRecorder) RecordPayoutJournal(ctx context.Context, payoutID, journalID string) (int64, error) {
	f.calls = append(f.calls, recordedJournal{scope: tenant.FromContext(ctx), payoutID: payoutID, journalID: journalID})
	return 1, f.err
}

func postedEvent(sourceType, sourceID, dedupeKey, journalID string) events.Event {
	return events.Event{
		Type: journalpost.EventRequestPosted, TenantID: "t-1", CompanyID: "c-1", EntityID: sourceID,
		Payload: map[string]any{"dedupe_key": dedupeKey, "source_type": sourceType, "source_id": sourceID, "journal_id": journalID},
	}
}

func subscribedBus(rec payoutJournalRecorder, enabled bool) *events.Bus {
	bus := events.NewBus()
	registerSubscribers(bus, func(context.Context, string, string) (bool, error) { return enabled, nil }, rec)
	return bus
}

func TestPayoutJournalSubscriberFillsTheDeferredPayout(t *testing.T) {
	rec := &fakeRecorder{}
	// The dispatcher's scope: its role stays, the tenant and company are the event's.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "other", Role: "system"})
	if ok, _ := subscribedBus(rec, true).PublishSkipping(ctx, postedEvent("tip_payout", "p-1", "tip_payout:p-1", "jr-1"), nil); !ok {
		t.Fatal("delivery failed")
	}
	if len(rec.calls) != 1 {
		t.Fatalf("calls = %+v, want one", rec.calls)
	}
	got := rec.calls[0]
	if got.payoutID != "p-1" || got.journalID != "jr-1" || got.scope.TenantID != "t-1" || got.scope.CompanyID != "c-1" || got.scope.Role != "system" {
		t.Fatalf("recorded %+v", got)
	}
}

func TestPayoutJournalSubscriberIgnoresOtherJournals(t *testing.T) {
	rec := &fakeRecorder{}
	bus := subscribedBus(rec, true)
	for _, ev := range []events.Event{
		postedEvent("sale", "s-1", "sale:s-1", "jr-1"),
		postedEvent("tip_payout", "p-1", "tip_payout_void:p-1", "jr-2"),
		postedEvent("tip_payout", "", "tip_payout:", "jr-3"),
		postedEvent("tip_payout", "p-1", "tip_payout:p-1", ""),
	} {
		if ok, _ := bus.PublishSkipping(context.Background(), ev, nil); !ok {
			t.Fatalf("delivery of %+v failed", ev.Payload)
		}
	}
	if len(rec.calls) != 0 {
		t.Fatalf("calls = %+v, want none", rec.calls)
	}
}

// Finance reports a posted journal once: tips paid while tips was on still get
// their journal when tips is off by then.
func TestPayoutJournalSubscriberFillsWhileTipsIsOff(t *testing.T) {
	rec := &fakeRecorder{}
	if ok, _ := subscribedBus(rec, false).PublishSkipping(context.Background(), postedEvent("tip_payout", "p-1", "tip_payout:p-1", "jr-1"), nil); !ok || len(rec.calls) != 1 {
		t.Fatalf("tips off: ok=%v calls=%+v, want the payout's journal filled", ok, rec.calls)
	}
}

func TestPayoutJournalSubscriberFailureIsRetried(t *testing.T) {
	rec := &fakeRecorder{err: errors.New("db down")}
	if ok, _ := subscribedBus(rec, true).PublishSkipping(context.Background(), postedEvent("tip_payout", "p-1", "tip_payout:p-1", "jr-1"), nil); ok {
		t.Fatal("a failed fill must fail the delivery so the outbox retries it")
	}
}

func TestManifestSubscribesToPostedJournals(t *testing.T) {
	if !slices.Contains(pluginManifest.Events.Subscribes, string(journalpost.EventRequestPosted)) {
		t.Fatalf("subscribes = %v", pluginManifest.Events.Subscribes)
	}
}
