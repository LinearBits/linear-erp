package service

import (
	"context"
	"fmt"

	eventstypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	issuedTicketEntity = "IssuedTicket"
	ticketingPluginID  = "ticketing"
	pageSize           = 200
	// cancelledEventVoidReason is stored on every ticket a cancellation voids.
	cancelledEventVoidReason = "event cancelled"
)

// voidEventTickets voids the cancelled event's unused tickets in the
// cancellation's transaction, so none of them admits anyone; the
// issued_tickets_void_restock trigger returns each unit to its ticket type.
// Checked-in tickets were used and stay as they are.
func (s *Service) voidEventTickets(ctx context.Context, eventID string) error {
	if s.deps.PluginEnabled != nil {
		enabled, err := s.deps.PluginEnabled(ctx, tenant.FromContext(ctx).TenantID, ticketingPluginID)
		if err != nil {
			return fmt.Errorf("check plugin %q: %w", ticketingPluginID, err)
		}
		if !enabled {
			return nil
		}
	}
	tickets, err := s.locked(ctx, issuedTicketEntity, map[string]any{"event_id": eventID, "status": "issued"})
	if err != nil {
		return err
	}
	for _, ticket := range tickets {
		id := conv.AsString(ticket["id"])
		voided, err := s.deps.CRUD.Void(ctx, issuedTicketEntity, id, cancelledEventVoidReason)
		if err != nil {
			return err
		}
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), issuedTicketEntity, id, ticket, voided); err != nil {
			return err
		}
	}
	return nil
}

// cancelEventSessions cancels the sessions of the cancelled event that are not
// over, in the cancellation's transaction.
func (s *Service) cancelEventSessions(ctx context.Context, eventID string) error {
	open := []any{"draft", "scheduled", "published", "active"}
	sessions, err := s.locked(ctx, eventstypes.EntityEventSession, map[string]any{"event_id": eventID, "status": map[string]any{"$in": open}})
	if err != nil {
		return err
	}
	for _, session := range sessions {
		id := conv.AsString(session["id"])
		cancelled, err := s.deps.CRUD.Update(ctx, eventstypes.EntityEventSession, id, map[string]any{"status": "cancelled"})
		if err != nil {
			return err
		}
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), eventstypes.EntityEventSession, id, session, cancelled); err != nil {
			return err
		}
	}
	return nil
}

// locked reads and locks every record that matches filter and is not voided.
func (s *Service) locked(ctx context.Context, entity string, filter map[string]any) ([]map[string]any, error) {
	var out []map[string]any
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.deps.CRUD.ListForUpdate(ctx, entity, filter, pageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if !conv.ToBool(row["voided"]) {
				out = append(out, row)
			}
		}
		if len(rows) < pageSize {
			return out, nil
		}
	}
}
