package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// A record finance writes past its entity service is announced in the write's
// own transaction, so that a rule of the company may refuse the change and a
// workflow may start on it. What has happened already (a card provider paid or
// gave back the money) and what follows from a document the rules have judged
// (its journal) is announced under rulehooks.Settled.

type afterProviderKey struct{}

// afterProvider marks work that books what a payment provider has done with the
// money already. No rule of the company is asked about it, whichever record it
// touches.
func afterProvider(ctx context.Context) context.Context {
	return rulehooks.Settled(context.WithValue(ctx, afterProviderKey{}, true))
}

func isAfterProvider(ctx context.Context) bool {
	done, _ := ctx.Value(afterProviderKey{}).(bool)
	return done
}

// announce publishes the one event of such a change: the stored row, marked as
// the change. before is the row as it was, nil for a new one. eventType is the
// event finance has for the change, "" for the general one of any record, and
// said what that event has always told. A write that only repeated what was
// stored changed no record: finance's own event says so by carrying no mark, and
// the general one is not sent.
func (s *DefaultService) announce(ctx context.Context, entity, id string, eventType events.Type, before, said map[string]any) error {
	stored, err := s.Repo().Get(ctx, entity, id)
	if err != nil {
		return fmt.Errorf("read %s to announce it: %w", entity, err)
	}
	payload := entitypolicy.WithoutSecretFields(stored)
	if payload == nil {
		payload = make(map[string]any, len(said)+1)
	}
	maps.Copy(payload, said)
	payload["entity_name"] = entity
	from, to := crud.Stringify(before["status"]), crud.Stringify(stored["status"])
	general := events.EntityCreated
	switch {
	case before == nil:
		events.MarkRecordChange(payload, events.RecordCreated, "", to)
	case !rowChanged(before, stored):
		if eventType == "" {
			return nil
		}
	case from != to:
		general = events.EntityStatusChanged
		events.MarkRecordChange(payload, events.RecordUpdated, from, to)
	default:
		general = events.EntityUpdated
		events.MarkRecordChange(payload, events.RecordUpdated, "", "")
	}
	return events.PublishDomainEvent(rulehooks.WithBefore(ctx, before), s.deps.EventBus, s.deps.Outbox, cmp.Or(eventType, general),
		crud.Stringify(stored["tenant_id"]), crud.Stringify(stored["company_id"]), id, entity, payload)
}

// announceMove is crud.PublishStatusChange for a record that finance moved with
// SQL of its own, which does not return the row.
func (s *DefaultService) announceMove(ctx context.Context, entity, id string, before map[string]any) error {
	stored, err := s.Repo().Get(ctx, entity, id)
	if err != nil {
		return fmt.Errorf("read %s to announce it: %w", entity, err)
	}
	return crud.PublishStatusChange(ctx, entity, id, before, stored)
}

// announceProviderReceipt tells of a payment that was recorded after a provider
// took the money (invoicePayments.record): its save publishes nothing itself.
func (s *DefaultService) announceProviderReceipt(ctx context.Context, id string) error {
	if !isAfterProvider(ctx) {
		return nil
	}
	return s.announce(ctx, "Payment", id, "", nil, nil)
}

// rowChanged reports whether a record says anything new, but for the columns
// named.
func rowChanged(before, after map[string]any, but ...string) bool {
	but = append(but, "updated_at", "version")
	names := slices.DeleteFunc(slices.Collect(maps.Keys(after)), func(name string) bool {
		return slices.Contains(but, name)
	})
	return len(entitypolicy.ChangedFields(before, after, names)) > 0
}

type ownJournalKey struct{}

// ownJournal marks a posting that nothing but its journal records, so that the
// rules of the company are asked about the journal.
func ownJournal(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownJournalKey{}, true)
}

// announceJournal tells of a journal posted for a document. The company's rules
// have judged that document, so they are not asked again, except about a journal
// that stands for itself: ownJournal, or a difference booked from a bank
// statement.
func (s *DefaultService) announceJournal(ctx context.Context, journal *types.Journal) error {
	if own, _ := ctx.Value(ownJournalKey{}).(bool); !own && journal.ReferenceType != bankLineReference {
		ctx = rulehooks.Settled(ctx)
	}
	return s.announce(ctx, "JournalEntry", journal.ID, "", nil, nil)
}
