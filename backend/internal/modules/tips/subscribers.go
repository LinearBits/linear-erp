package tips

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// payoutSourceType is the source type a payout journal is requested under:
// the payout's journal reference type, which journalpost.DeferringPost files
// it by.
const payoutSourceType = "tip_payout"

// payoutJournalRecorder links a posted payout journal to its paid tips.
type payoutJournalRecorder interface {
	RecordPayoutJournal(ctx context.Context, payoutID, journalID string) (int64, error)
}

// registerSubscribers fills the journal of a payout that deferred it once
// finance reports it posted. Not gated on tips being on: the payout's tips
// were paid while it was, and finance reports once, so a skipped report would
// leave them without their journal for good. The fill only touches that
// payout's entries still without a journal, so a redelivery changes nothing.
func registerSubscribers(bus *events.Bus, _ events.PluginEnabledFn, rec payoutJournalRecorder) {
	if bus == nil {
		return
	}
	bus.Subscribe(journalpost.EventRequestPosted, "tips.payout_journal", func(ctx context.Context, ev events.Event) error {
		return onJournalRequestPosted(ctx, rec, ev)
	})
}

func onJournalRequestPosted(ctx context.Context, rec payoutJournalRecorder, ev events.Event) error {
	field := func(name string) string { return strings.TrimSpace(crud.Stringify(ev.Payload[name])) }
	payoutID, journalID := field("source_id"), field("journal_id")
	// Only a payout's own journal: a reversal or another document filed
	// under the same source type has a different dedupe key.
	if field("source_type") != payoutSourceType || payoutID == "" || journalID == "" ||
		field("dedupe_key") != payoutSourceType+":"+payoutID {
		return nil
	}
	// Keep the outbox dispatcher's scope (its role lets a system delivery
	// through permission checks; RLS stays confined to the event's tenant),
	// only pinned to the event's tenant and company.
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = ev.TenantID, ev.CompanyID
	_, err := rec.RecordPayoutJournal(tenant.WithScope(ctx, scope), payoutID, journalID)
	return err
}
