package service

import (
	"context"
	"crypto/rand"
	"math/big"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) applyTicketTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "ticket"
	transition.RequiredMessage = "issued ticket is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeIssuedTicketUpdate,
	})
}

// IssueNewTicket sells one ticket of a ticket type: in one transaction it
// locks the type, checks it is on sale, takes one unit of quantity_available
// and creates an issued ticket with an unguessable code.
func (s *Service) IssueNewTicket(ctx context.Context, req map[string]any) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.IssueNewTicket")
	defer span.End()
	typeID := strings.TrimSpace(conv.AsString(req["ticket_type_id"]))
	if typeID == "" {
		return nil, apperr.Validation("ticket_type_id is required")
	}
	var created map[string]any
	err := s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port, err := s.inventoryPort(txCtx)
		if err != nil {
			return err
		}
		now := s.deps.Now(txCtx)
		ticket := map[string]any{
			"ticket_type_id": typeID,
			"event_id":       strings.TrimSpace(conv.AsString(req["event_id"])),
		}
		ticketType, err := drawTicketInventory(txCtx, port, ticket, now, s.companyLocation(txCtx, port))
		if err != nil {
			return err
		}
		if ticket["event_id"] == "" {
			ticket["event_id"] = strings.TrimSpace(conv.AsString(ticketType["event_id"]))
		}
		if ticket["event_id"] == "" {
			return apperr.Validation("event_id is required")
		}
		if err := lockEventForSale(txCtx, port, conv.AsString(ticket["event_id"])); err != nil {
			return err
		}
		if customerID := strings.TrimSpace(conv.AsString(req["customer_id"])); customerID != "" {
			if customer, err := port.Get(txCtx, "Customer", customerID); err != nil || customer == nil {
				return apperr.Validation("customer " + customerID + " was not found")
			}
			ticket["customer_id"] = customerID
		}
		code, err := generateTicketCode()
		if err != nil {
			return apperr.Internal("ticket code generation failed", err)
		}
		ticket["ticket_code"] = code
		ticket["status"] = "issued"
		ticket["issued_at"] = now.UTC().Format(time.RFC3339Nano)
		name := strings.TrimSpace(conv.AsString(req["name"]))
		if name == "" {
			name = strings.TrimSpace(conv.AsString(ticketType["name"]))
		}
		if name != "" {
			ticket["name"] = name
		}
		created, err = port.Create(txCtx, "IssuedTicket", ticket)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// eventSaleStatuses are the event statuses that sell tickets: the ones the
// box office lists as open. A draft is not announced yet; a cancelled or
// completed event is over, though its ticket types stay active.
var eventSaleStatuses = map[string]bool{"scheduled": true, "published": true, "active": true}

// soldTicketStatuses are the tickets that hold a seat: voiding gives it back.
var soldTicketStatuses = []any{"issued", "checked_in"}

// lockEventForSale locks the event row and refuses a sale when the event is
// not on sale or its capacity (0 = none set) is taken. The lock makes two
// sales of the last seat run one after the other, so the second counts the
// first one's ticket.
func lockEventForSale(ctx context.Context, port plugincaps.CRUDPort, eventID string) error {
	rows, _, err := port.ListForUpdate(ctx, "Event", map[string]any{"id": eventID}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0] == nil {
		return apperr.Validation("event " + eventID + " was not found")
	}
	event := rows[0]
	switch status := entityplugin.StatusOf(event); {
	case status == "cancelled" || status == "completed":
		return apperr.Validation("the event is " + status + "; its tickets are no longer on sale")
	case !eventSaleStatuses[status]:
		return apperr.Validation("the event is not scheduled or published yet; its tickets are not on sale")
	}
	capacity, _ := conv.AsWholeInt64(event["capacity"])
	if capacity <= 0 {
		return nil
	}
	sold, err := port.Count(ctx, "IssuedTicket", map[string]any{
		"event_id": eventID,
		"status":   map[string]any{"$in": soldTicketStatuses},
	})
	if err != nil {
		return err
	}
	if sold >= capacity {
		return apperr.Conflict("the event is sold out")
	}
	return nil
}

// requireEventAdmits refuses a check-in for an event that was cancelled or is
// over: its tickets stay issued, but they no longer admit anyone.
func (s *Service) requireEventAdmits(ctx context.Context, eventID string) error {
	eventID = strings.TrimSpace(eventID)
	if eventID == "" {
		return apperr.Validation("the ticket has no event")
	}
	event, err := s.deps.CRUD.Get(ctx, "Event", eventID)
	if err != nil || event == nil {
		return apperr.Validation("event " + eventID + " was not found")
	}
	switch status := entityplugin.StatusOf(event); status {
	case "cancelled":
		return apperr.Validation("the event was cancelled; its tickets cannot be redeemed")
	case "completed":
		return apperr.Validation("the event is over; its tickets cannot be redeemed")
	}
	return nil
}

// ticketCodeAlphabet omits 0/O and 1/I so codes can be read aloud; 16
// characters from 32 symbols give 80 random bits.
const ticketCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateTicketCode() (string, error) {
	max := big.NewInt(int64(len(ticketCodeAlphabet)))
	var sb strings.Builder
	for i := 0; i < 16; i++ {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(ticketCodeAlphabet[n.Int64()])
	}
	return sb.String(), nil
}

// RedeemTicket transitions an issued ticket to checked_in, unless its event
// was cancelled or is over.
func (s *Service) RedeemTicket(ctx context.Context, data map[string]any) error {
	if data != nil && conv.ToBool(data["archived"]) {
		return apperr.Validation("an archived ticket cannot be redeemed")
	}
	if data != nil && entityplugin.StatusOf(data) == "issued" {
		if err := s.requireEventAdmits(ctx, conv.AsString(data["event_id"])); err != nil {
			return err
		}
	}
	return s.applyTicketTransition(ctx, "RedeemTicket", data, entityplugin.LifecycleTransition{
		From:           []string{"issued"},
		To:             "checked_in",
		TimestampField: "checked_in_at",
		FromMessage:    "only issued tickets can be redeemed",
	})
}

// VoidTicketRequest is the voidTicket payload: the issued ticket and why it is
// voided.
type VoidTicketRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// VoidTicket cancels a sold ticket that was not used: with the ticket row
// locked it refuses a checked-in or already-voided ticket, then marks it
// voided with the reason. The issued_tickets_void_restock trigger puts the
// unit back on its ticket type's quantity_available in the same transaction.
func (s *Service) VoidTicket(ctx context.Context, req VoidTicketRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.VoidTicket")
	defer span.End()
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("issued ticket is required")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, apperr.Validation("a reason is required to void a ticket")
	}
	var voided map[string]any
	err := s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.deps.CRUD.ListForUpdate(txCtx, "IssuedTicket", map[string]any{"id": id}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 || rows[0] == nil {
			return apperr.NotFound("IssuedTicket", id)
		}
		ticket := rows[0]
		switch status := entityplugin.StatusOf(ticket); {
		case status == "voided" || conv.ToBool(ticket["voided"]):
			return apperr.Validation("the ticket is already voided")
		case status == "checked_in":
			return apperr.Validation("a checked-in ticket cannot be voided")
		case status != "issued":
			return apperr.Validation("only issued tickets can be voided")
		}
		voided, err = s.deps.CRUD.Void(txCtx, "IssuedTicket", id, reason)
		return err
	})
	if err != nil {
		return nil, err
	}
	return voided, nil
}

// inventoryPort returns the CRUD port for the ticket-type draw-down. It fails
// closed unless the issuance runs inside a transaction, so the inventory
// decrement and the ticket write commit together.
func (s *Service) inventoryPort(ctx context.Context) (plugincaps.CRUDPort, error) {
	if db.TxFromContext(ctx) == nil {
		return nil, apperr.Internal("ticket inventory changes require a transaction", nil)
	}
	return s.deps.CRUD, nil
}

// companyLocation is the current company's timezone, UTC when unset or
// unreadable.
func (s *Service) companyLocation(ctx context.Context, port plugincaps.CRUDPort) *time.Location {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" || port == nil {
		return time.UTC
	}
	company, err := port.Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return time.UTC
	}
	return validitywindow.Location(conv.AsString(company["timezone"]))
}

// drawTicketInventory locks the ticket's type row, checks the type is on sale
// at now (sales_start/sales_end under the whole-day rule in loc: a date-only
// end stays open through that day) and takes one unit from its
// quantity_available. It returns the locked type row.
func drawTicketInventory(ctx context.Context, port plugincaps.CRUDPort, ticket map[string]any, now time.Time, loc *time.Location) (map[string]any, error) {
	typeID := strings.TrimSpace(conv.AsString(ticket["ticket_type_id"]))
	if typeID == "" {
		return nil, apperr.Validation("ticket_type_id is required")
	}
	rows, _, err := port.ListForUpdate(ctx, "TicketType", map[string]any{"id": typeID}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0] == nil {
		return nil, apperr.NotFound("TicketType", typeID)
	}
	ticketType := rows[0]
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(ticketType["status"]))); status != "" && status != "active" {
		return nil, apperr.Validation("ticket type is not active")
	}
	if conv.ToBool(ticketType["archived"]) || conv.ToBool(ticketType["voided"]) {
		return nil, apperr.Validation("ticket type is not active")
	}
	typeEvent := strings.TrimSpace(conv.AsString(ticketType["event_id"]))
	ticketEvent := strings.TrimSpace(conv.AsString(ticket["event_id"]))
	if typeEvent != "" && ticketEvent != "" && typeEvent != ticketEvent {
		return nil, apperr.Validation("ticket type belongs to a different event")
	}
	salesStart, err := parseTicketTime(ticketType["sales_start"], "sales_start")
	if err != nil {
		return nil, err
	}
	salesEnd, err := parseTicketTime(ticketType["sales_end"], "sales_end")
	if err != nil {
		return nil, err
	}
	if salesStart != nil && now.Before(validitywindow.Start(*salesStart, loc)) {
		return nil, apperr.Validation("ticket sales have not started")
	}
	if salesEnd != nil && now.After(validitywindow.End(*salesEnd, loc)) {
		return nil, apperr.Validation("ticket sales have ended")
	}
	available, _ := conv.AsFloat64(ticketType["quantity_available"])
	if available < 1 {
		return nil, apperr.Conflict("ticket type is sold out")
	}
	if _, err := port.Update(ctx, "TicketType", typeID, map[string]any{"quantity_available": int64(available) - 1}); err != nil {
		return nil, err
	}
	return ticketType, nil
}
