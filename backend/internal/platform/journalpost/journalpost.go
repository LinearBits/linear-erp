// Package journalpost is how a suite gets a journal into the ledger without
// depending on finance being built or on for the tenant: it calls finance's
// journal request ledger (plugincaps.CapJournalRequests) when that resolves,
// and otherwise puts the request on the transactional outbox in the caller's
// transaction, where finance picks it up (and keeps retrying it) once it can.
// Finance deduplicates by the entry's dedupe key, so a request that travels
// both ways posts once.
package journalpost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// EventPostRequested carries a plugincaps.JournalRequest.
	EventPostRequested events.Type = "finance.journal_post_requested"
	// EventReverseRequested carries a plugincaps.JournalReversal.
	EventReverseRequested events.Type = "finance.journal_reverse_requested"
	// EventRequestPosted is finance's report that a journal it took on a
	// deferred path (the outbox, a retry) has posted: {dedupe_key,
	// source_type, source_id, journal_id}. A suite that deferred a journal and
	// keeps its id subscribes to it.
	EventRequestPosted events.Type = "finance.journal_request_posted"
)

// ErrNoRoute: finance is unreachable and there is no outbox to defer to.
var ErrNoRoute = errors.New("journalpost: finance is unavailable and no outbox is configured")

// Submit hands req to finance now, or defers it on the outbox.
func Submit(ctx context.Context, reg pluginkit.ServiceRegistry, outbox events.OutboxWriter, req plugincaps.JournalRequest) (plugincaps.JournalRequestOutcome, error) {
	if strings.TrimSpace(req.Entry.DedupeKey) == "" {
		return plugincaps.JournalRequestOutcome{}, fmt.Errorf("journalpost: %s %s has no dedupe key", req.SourceType, req.SourceID)
	}
	if strings.TrimSpace(req.Entry.CompanyID) == "" {
		req.Entry.CompanyID = tenant.FromContext(ctx).CompanyID
	}
	if req.Entry.Date.IsZero() {
		// Dated now, not when finance gets to it: a deferred journal belongs to
		// the day its record changed (finance takes the company's calendar day
		// of this instant).
		req.Entry.Date = time.Now().UTC()
	}
	port, err := resolve(ctx, reg)
	if err == nil {
		return port.PostOrQueue(ctx, req)
	}
	if !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return plugincaps.JournalRequestOutcome{}, err
	}
	return defer_(ctx, outbox, EventPostRequested, req.Entry.CompanyID, req.SourceID, req.Entry.DedupeKey, req)
}

// Reverse asks finance to undo the journal keyed by rev.DedupeKey, now or
// through the outbox.
func Reverse(ctx context.Context, reg pluginkit.ServiceRegistry, outbox events.OutboxWriter, rev plugincaps.JournalReversal) (plugincaps.JournalRequestOutcome, error) {
	if strings.TrimSpace(rev.DedupeKey) == "" || strings.TrimSpace(rev.ReversalKey) == "" {
		return plugincaps.JournalRequestOutcome{}, fmt.Errorf("journalpost: reversal of %s %s needs both keys", rev.SourceType, rev.SourceID)
	}
	if strings.TrimSpace(rev.CompanyID) == "" {
		rev.CompanyID = tenant.FromContext(ctx).CompanyID
	}
	if rev.Date.IsZero() {
		rev.Date = time.Now().UTC()
	}
	port, err := resolve(ctx, reg)
	if err == nil {
		return port.ReverseOrCancel(ctx, rev)
	}
	if !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return plugincaps.JournalRequestOutcome{}, err
	}
	return defer_(ctx, outbox, EventReverseRequested, rev.CompanyID, rev.SourceID, rev.ReversalKey, rev)
}

func resolve(ctx context.Context, reg pluginkit.ServiceRegistry) (plugincaps.JournalRequestsPort, error) {
	if reg == nil {
		return nil, fmt.Errorf("journalpost: no registry: %w", plugincaps.ErrCapabilityUnavailable)
	}
	return pluginkit.Resolve[plugincaps.JournalRequestsPort](ctx, reg, plugincaps.CapJournalRequests)
}

// defer_ enqueues the request; the outbox writer joins the caller's
// transaction, so the request commits with the record that needs it.
func defer_(ctx context.Context, outbox events.OutboxWriter, typ events.Type, companyID, sourceID, key string, body any) (plugincaps.JournalRequestOutcome, error) {
	if outbox == nil {
		return plugincaps.JournalRequestOutcome{}, ErrNoRoute
	}
	payload, err := toPayload(body)
	if err != nil {
		return plugincaps.JournalRequestOutcome{}, err
	}
	scope := scopeTenant(ctx)
	if err := outbox.Enqueue(ctx, events.Event{
		Type:      typ,
		Version:   1,
		TenantID:  scope,
		CompanyID: companyID,
		EntityID:  sourceID,
		Payload:   payload,
		// Finance deduplicates per company: two companies may use one key.
		DedupKey: string(typ) + ":" + companyID + ":" + key,
	}); err != nil {
		return plugincaps.JournalRequestOutcome{}, fmt.Errorf("journalpost: enqueue %s: %w", typ, err)
	}
	return plugincaps.JournalRequestOutcome{Pending: true, LastError: "finance unavailable; deferred to the outbox"}, nil
}

func toPayload(body any) (map[string]any, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func fromPayload(ev events.Event, into any) error {
	raw, err := json.Marshal(ev.Payload)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

// DecodeRequest reads an EventPostRequested payload.
func DecodeRequest(ev events.Event) (plugincaps.JournalRequest, error) {
	var req plugincaps.JournalRequest
	if ev.Type != EventPostRequested {
		return req, fmt.Errorf("journalpost: %s is not %s", ev.Type, EventPostRequested)
	}
	err := fromPayload(ev, &req)
	return req, err
}

// DecodeReversal reads an EventReverseRequested payload.
func DecodeReversal(ev events.Event) (plugincaps.JournalReversal, error) {
	var rev plugincaps.JournalReversal
	if ev.Type != EventReverseRequested {
		return rev, fmt.Errorf("journalpost: %s is not %s", ev.Type, EventReverseRequested)
	}
	err := fromPayload(ev, &rev)
	return rev, err
}

func scopeTenant(ctx context.Context) string { return tenant.FromContext(ctx).TenantID }
