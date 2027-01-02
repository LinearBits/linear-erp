package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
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

// IssueNewTicket is the box office: it sells one ticket of a ticket type. A
// free type issues the ticket at once. A priced type bills it: it raises an
// issued sales invoice for the customer at the type's price, and the invoice
// issues the ticket for its line, so the ticket is billed once, on that
// invoice. A type sold as a product tracked by serial number or batch ships
// the units the request names ("warehouse_id", "serial_numbers", "batches");
// inventory chooses the ones left out.
func (s *Service) IssueNewTicket(ctx context.Context, req map[string]any) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.IssueNewTicket")
	defer span.End()
	typeID := strings.TrimSpace(conv.AsString(req["ticket_type_id"]))
	if typeID == "" {
		return nil, apperr.Validation("ticket_type_id is required")
	}
	var units plugincaps.UnitPick
	if err := conv.ToStruct(req, &units); err != nil {
		return nil, apperr.Validation("the serial numbers or batches of the ticket cannot be read")
	}
	var created map[string]any
	err := s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port, err := s.inventoryPort(txCtx)
		if err != nil {
			return err
		}
		ticketType, err := port.Get(txCtx, "TicketType", typeID)
		if err != nil || ticketType == nil {
			return apperr.NotFound("TicketType", typeID)
		}
		customerID := strings.TrimSpace(conv.AsString(req["customer_id"]))
		reqEventID := strings.TrimSpace(conv.AsString(req["event_id"]))
		typeEventID := strings.TrimSpace(conv.AsString(ticketType["event_id"]))
		if reqEventID != "" && typeEventID != "" && reqEventID != typeEventID {
			return apperr.Validation("this ticket type belongs to another event")
		}
		holderName := strings.TrimSpace(conv.AsString(req["name"]))
		if price := conv.ToFloat64(ticketType["price"]); price > 0 {
			created, err = s.billBoxOfficeTicket(txCtx, ticketType, customerID, holderName, price, units)
			return err
		}
		created, err = s.issueTicket(txCtx, port, issueRequest{
			TicketTypeID: typeID,
			EventID:      reqEventID,
			CustomerID:   customerID,
			Name:         holderName,
		}, s.deps.Now(txCtx), s.companyLocation(txCtx, port))
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// billBoxOfficeTicket raises the invoice for one priced ticket and returns the
// ticket its line issued, with the invoice's id and number. units are the ones
// the seller named for a type sold as a tracked product.
func (s *Service) billBoxOfficeTicket(ctx context.Context, ticketType map[string]any, customerID, holderName string, price float64, units plugincaps.UnitPick) (map[string]any, error) {
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if err := authz.CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	if wid := strings.TrimSpace(units.WarehouseID); wid != "" {
		wh, err := s.deps.CRUD.Get(ctx, "Warehouse", wid)
		if err != nil {
			return nil, err
		}
		if wh == nil || conv.AsString(wh["company_id"]) != tenant.FromContext(ctx).CompanyID {
			return nil, apperr.NotFound("Warehouse", wid)
		}
		if allowed, limited := plugincaps.StrictBranchLimit(ctx, authz, "invoice", plugincaps.ActionCreate); limited {
			ok := false
			for _, id := range allowed {
				if id == wid {
					ok = true
					break
				}
			}
			if !ok {
				return nil, apperr.Forbidden("this warehouse is outside your scope")
			}
		}
		if !authz.PassesDataScope(ctx, "warehouse", wh) {
			return nil, apperr.Forbidden("this warehouse is outside your scope")
		}
	}
	if customerID == "" {
		return nil, apperr.Validation("This ticket has a price. Choose the customer to bill for it.").
			WithDetails(map[string]any{"reason": "customer_required"})
	}
	creator, err := s.invoiceCreator()
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(conv.AsString(ticketType["name"]))
	line := map[string]any{
		"ticket_type_id": conv.AsString(ticketType["id"]),
		"description":    strings.TrimSpace("Ticket: " + name),
		"quantity":       1,
		"unit_price":     price,
	}
	if product := strings.TrimSpace(conv.AsString(ticketType["product_id"])); product != "" {
		line["product_id"] = product
		if err := pluginkit.NameLineUnits(ctx, s.deps.Registry, line, units); err != nil {
			return nil, err
		}
	}
	payload := map[string]any{
		"invoice_type": "sales",
		"status":       "sent",
		"customer_id":  customerID,
		"items":        []any{line},
	}
	if currency := strings.TrimSpace(conv.AsString(ticketType["currency"])); currency != "" {
		payload["currency"] = currency
	}
	invoice, err := creator.Create(ctx, payload)
	if err != nil {
		return nil, err
	}
	invoiceID := conv.AsString(invoice["id"])
	tickets, err := s.sourceTickets(ctx, "invoice_id", invoiceID)
	if err != nil {
		return nil, err
	}
	if len(tickets) == 0 {
		return nil, apperr.Internal("the ticket invoice issued no ticket", nil)
	}
	ticket := tickets[0]
	if holderName != "" {
		if _, err := s.deps.CRUD.Update(ctx, "IssuedTicket", conv.AsString(ticket["id"]), map[string]any{"name": holderName}); err != nil {
			return nil, err
		}
		ticket["name"] = holderName
	}
	ticket["invoice_number"] = invoice["invoice_number"]
	return ticket, nil
}

// issueRequest is one ticket to issue.
type issueRequest struct {
	TicketTypeID string
	EventID      string
	CustomerID   string
	Name         string
	// Source names the document line unit that billed the ticket
	// (sale_id or invoice_id, source_line, source_unit).
	Source    map[string]any
	UnitPrice float64
	Currency  string
	// Replay issues a ticket an offline till sale already took payment for:
	// past the sales window and the event's capacity.
	Replay bool
}

// issueTicket locks the type and the event, checks they are on sale, takes
// one unit of quantity_available and creates the ticket with an unguessable
// code. It runs in the caller's transaction.
func (s *Service) issueTicket(ctx context.Context, port plugincaps.CRUDPort, req issueRequest, now time.Time, loc *time.Location) (map[string]any, error) {
	ticket := map[string]any{
		"id":             uuid.NewString(),
		"ticket_type_id": req.TicketTypeID,
		"event_id":       req.EventID,
	}
	ticketType, err := drawTicketInventory(ctx, port, ticket, now, loc, req.Replay)
	if err != nil {
		return nil, err
	}
	if ticket["event_id"] == "" {
		ticket["event_id"] = strings.TrimSpace(conv.AsString(ticketType["event_id"]))
	}
	if ticket["event_id"] == "" {
		return nil, apperr.Validation("event_id is required")
	}
	eventStatus, err := lockEventForSale(ctx, port, conv.AsString(ticket["event_id"]), req.Replay)
	if err != nil {
		return nil, err
	}
	if req.CustomerID != "" {
		if customer, err := port.Get(ctx, "Customer", req.CustomerID); err != nil || customer == nil {
			return nil, apperr.Validation("customer " + req.CustomerID + " was not found")
		}
		ticket["customer_id"] = req.CustomerID
	}
	code, err := generateTicketCode()
	if err != nil {
		return nil, apperr.Internal("ticket code generation failed", err)
	}
	ticket["ticket_code"] = code
	ticket["status"] = "issued"
	ticket["issued_at"] = now.UTC().Format(time.RFC3339Nano)
	name := req.Name
	if name == "" {
		name = strings.TrimSpace(conv.AsString(ticketType["name"]))
	}
	if name != "" {
		ticket["name"] = name
	}
	for k, v := range req.Source {
		ticket[k] = v
	}
	if len(req.Source) > 0 {
		ticket["unit_price"] = req.UnitPrice
		currency := req.Currency
		if currency == "" {
			currency = strings.TrimSpace(conv.AsString(ticketType["currency"]))
		}
		if currency != "" {
			ticket["currency"] = currency
		}
	}
	created, err := port.Create(ctx, "IssuedTicket", ticket)
	if err != nil {
		return nil, err
	}
	if req.Replay {
		// The customer has paid for it and holds it.
		ctx = rulehooks.Settled(ctx)
	}
	if err := crud.PublishCreated(ctx, "IssuedTicket", conv.AsString(created["id"]), created); err != nil {
		return nil, err
	}
	if !req.Replay || eventStatus != "cancelled" {
		return created, nil
	}
	// An offline sale that reaches the server after its event was cancelled
	// was paid for: its ticket is kept, voided as refund due, as the
	// cancellation voided the tickets sold before it.
	return voidOne(ctx, port, created, replayedForCancelledEvent)
}

// voidOne voids a locked ticket and tells of it.
func voidOne(ctx context.Context, port plugincaps.CRUDPort, ticket map[string]any, reason string) (map[string]any, error) {
	id := conv.AsString(ticket["id"])
	voided, err := port.Void(ctx, "IssuedTicket", id, reason)
	if err != nil {
		return nil, err
	}
	return voided, crud.PublishStatusChange(ctx, "IssuedTicket", id, ticket, voided)
}

const replayedForCancelledEvent = "The event was cancelled before this offline sale reached the server: refund the customer."

// eventSaleStatuses are the event statuses that sell tickets: the ones the
// box office lists as open. A draft is not announced yet; a cancelled or
// completed event is over, though its ticket types stay active.
var eventSaleStatuses = map[string]bool{"scheduled": true, "published": true, "active": true}

// soldTicketStatuses are the tickets that hold a seat: voiding gives it back.
var soldTicketStatuses = []any{"issued", "checked_in"}

// lockEventForSale locks the event row and refuses a sale when the event is
// not on sale or its capacity (0 = none set) is taken; a replayed offline
// sale was already paid for, so only the lock applies. It reports the
// event's status. The lock makes two
// sales of the last seat run one after the other, so the second counts the
// first one's ticket.
func lockEventForSale(ctx context.Context, port plugincaps.CRUDPort, eventID string, replay bool) (string, error) {
	rows, _, err := port.ListForUpdate(ctx, "Event", map[string]any{"id": eventID}, 1, 0)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 || rows[0] == nil {
		return "", apperr.Validation("event " + eventID + " was not found")
	}
	event := rows[0]
	status := entityplugin.StatusOf(event)
	capacity, _ := conv.AsWholeInt64(event["capacity"])
	if replay {
		return status, markSeatTaken(ctx, eventID, capacity)
	}
	switch {
	case status == "cancelled" || status == "completed":
		return status, apperr.Validation("the event is " + status + "; its tickets are no longer on sale")
	case !eventSaleStatuses[status]:
		return status, apperr.Validation("the event is not scheduled or published yet; its tickets are not on sale")
	}
	if capacity <= 0 {
		return status, nil
	}
	sold, err := port.Count(ctx, "IssuedTicket", map[string]any{
		"event_id": eventID,
		"status":   map[string]any{"$in": soldTicketStatuses},
	})
	if err != nil {
		return status, err
	}
	if sold >= capacity {
		return status, apperr.Conflict("the event is sold out")
	}
	return status, markSeatTaken(ctx, eventID, capacity)
}

// markSeatTaken writes to the locked event row, changing nothing: at repeatable
// read a sale that waited for the lock would count without the ticket just
// sold, and the write makes it fail to serialize and count again.
func markSeatTaken(ctx context.Context, eventID string, capacity int64) error {
	tx := db.TxFromContext(ctx)
	if capacity <= 0 || tx == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE events SET updated_at = updated_at WHERE id = $1 AND tenant_id::text = $2`,
		eventID, tenant.FromContext(ctx).TenantID); err != nil {
		return fmt.Errorf("mark event seat taken: %w", err)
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
	if conv.ToBool(event["archived"]) || conv.ToBool(event["voided"]) {
		return apperr.Validation("the event was archived; its tickets cannot be redeemed")
	}
	switch status := entityplugin.StatusOf(event); status {
	case "draft":
		return apperr.Validation("the event is still a draft; its tickets cannot be redeemed")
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

// VoidTicket cancels a free ticket that was not used: with the ticket row
// locked it refuses a billed ticket (it is given back on its invoice or at
// the till), a checked-in or an already-voided one, then marks it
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
		if err := billingRefusal(ticket); err != nil {
			return err
		}
		switch status := entityplugin.StatusOf(ticket); {
		case status == "voided" || conv.ToBool(ticket["voided"]):
			return apperr.Validation("the ticket is already voided")
		case status == "checked_in":
			return apperr.Validation("a checked-in ticket cannot be voided")
		case status != "issued":
			return apperr.Validation("only issued tickets can be voided")
		}
		voided, err = voidOne(txCtx, s.deps.CRUD, ticket, reason)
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
// quantity_available. A replayed offline sale skips the checks and takes a
// unit only while one is left. It returns the locked type row.
func drawTicketInventory(ctx context.Context, port plugincaps.CRUDPort, ticket map[string]any, now time.Time, loc *time.Location, replay bool) (map[string]any, error) {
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
	available, _ := conv.AsFloat64(ticketType["quantity_available"])
	if replay {
		if available >= 1 {
			if err := takeOne(ctx, port, ticketType, int64(available)); err != nil {
				return nil, err
			}
		}
		return ticketType, nil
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
	if available < 1 {
		return nil, apperr.Conflict("ticket type is sold out")
	}
	if err := takeOne(ctx, port, ticketType, int64(available)); err != nil {
		return nil, err
	}
	return ticketType, nil
}

// takeOne takes a unit of the locked ticket type and tells of it when it was
// the last one: each ticket sold before that is told of itself.
func takeOne(ctx context.Context, port plugincaps.CRUDPort, ticketType map[string]any, available int64) error {
	id := conv.AsString(ticketType["id"])
	row, err := port.Update(ctx, "TicketType", id, map[string]any{"quantity_available": available - 1})
	if err != nil || available > 1 {
		return err
	}
	return crud.PublishUpdated(ctx, "TicketType", id, ticketType, row)
}
