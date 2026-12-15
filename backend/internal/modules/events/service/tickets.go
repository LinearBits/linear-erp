package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	issuedTicketEntity = "IssuedTicket"
	ticketingPluginID  = "ticketing"
	ticketPageSize     = 200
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
	filter := map[string]any{"event_id": eventID, "status": "issued"}
	var ids []string
	for offset := int32(0); ; offset += ticketPageSize {
		rows, _, err := s.deps.CRUD.ListForUpdate(ctx, issuedTicketEntity, filter, ticketPageSize, offset)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if !conv.ToBool(row["voided"]) {
				ids = append(ids, conv.AsString(row["id"]))
			}
		}
		if len(rows) < ticketPageSize {
			break
		}
	}
	for _, id := range ids {
		if _, err := s.deps.CRUD.Void(ctx, issuedTicketEntity, id, cancelledEventVoidReason); err != nil {
			return err
		}
	}
	return nil
}
