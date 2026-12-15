package journalpost

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// DeferringPost is finance.post for a suite outside finance. While finance
// resolves for the tenant it is finance.post itself, so a refusal still fails
// the caller's step. When finance is not built or is off for the tenant, an
// entry with a dedupe key goes on the outbox in the caller's transaction and
// the result is Posted and Deferred with no EntryID: finance's journal request
// ledger posts it once it can. Without an outbox (or a dedupe key to post it
// once by) the unavailable error is returned as before.
func DeferringPost(reg pluginkit.ServiceRegistry, outbox events.OutboxWriter) plugincaps.FinancePostPort {
	return &deferringPost{FinancePostPort: pluginkit.FinancePostFromRegistry(reg), outbox: outbox}
}

type deferringPost struct {
	plugincaps.FinancePostPort
	outbox events.OutboxWriter
}

var sourceTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (d *deferringPost) PostJournalEntry(ctx context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	res, err := d.FinancePostPort.PostJournalEntry(ctx, req)
	if err == nil || !errors.Is(err, plugincaps.ErrCapabilityUnavailable) || d.outbox == nil || strings.TrimSpace(req.DedupeKey) == "" {
		return res, err
	}
	source := strings.ToLower(strings.TrimSpace(req.ReferenceType))
	if !sourceTypePattern.MatchString(source) {
		source = "journal"
	}
	sourceID := strings.TrimSpace(req.ReferenceID)
	if sourceID == "" {
		sourceID = req.DedupeKey
	}
	if _, derr := Submit(ctx, nil, d.outbox, plugincaps.JournalRequest{
		SourceType: source, SourceID: sourceID, SourceNumber: req.ReferenceNumber, Entry: req,
	}); derr != nil {
		return plugincaps.JournalPostResult{}, errors.Join(err, derr)
	}
	return plugincaps.JournalPostResult{Posted: true, Deferred: true}, nil
}
