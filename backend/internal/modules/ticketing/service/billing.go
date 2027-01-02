package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const quantityEpsilon = 0.00005

var _ plugincaps.SourceBillingPort = (*Service)(nil)

// sourceField is the ticket column naming the document that billed it.
func sourceField(src plugincaps.BillingSource) (string, error) {
	switch src.Type {
	case plugincaps.BillingSourceSale:
		return "sale_id", nil
	case plugincaps.BillingSourceInvoice:
		return "invoice_id", nil
	}
	return "", apperr.Internal("unknown billing source "+src.Type, nil)
}

// BillSource issues one ticket per unit of each line that sells admissions:
// a line naming its ticket type, or a line of a product a ticket type is sold
// as. A unit already issued for the line is returned as it is, so a repeated
// document issues nothing twice.
func (s *Service) BillSource(ctx context.Context, src plugincaps.BillingSource, lines []plugincaps.BillingLine) ([]plugincaps.BilledItem, error) {
	field, err := sourceField(src)
	if err != nil || strings.TrimSpace(src.ID) == "" {
		return nil, apperr.Internal("billing source is required", err)
	}
	port, err := s.inventoryPort(ctx)
	if err != nil {
		return nil, err
	}
	typeOf, err := s.lineTicketTypes(ctx, lines)
	if err != nil {
		return nil, err
	}
	if len(typeOf) == 0 {
		return nil, nil
	}
	issued, err := s.sourceTickets(ctx, field, src.ID)
	if err != nil {
		return nil, err
	}
	have := map[[2]int]map[string]any{}
	for _, t := range issued {
		have[[2]int{ticketInt(t["source_line"]), ticketInt(t["source_unit"])}] = t
	}
	now := s.deps.Now(ctx)
	loc := s.companyLocation(ctx, port)
	var out []plugincaps.BilledItem
	for _, line := range lines {
		typeID, ok := typeOf[line.Line]
		if !ok {
			continue
		}
		units := int(math.Round(line.Quantity))
		if line.Quantity < 0 || math.Abs(line.Quantity-float64(units)) > quantityEpsilon {
			return nil, apperr.Validation(fmt.Sprintf("line %d sells event tickets; tickets are sold in whole units", line.Line+1))
		}
		for u := 0; u < units; u++ {
			ticket, ok := have[[2]int{line.Line, u}]
			if !ok {
				ticket, err = s.issueTicket(ctx, port, issueRequest{
					TicketTypeID: typeID,
					CustomerID:   strings.TrimSpace(src.CustomerID),
					Source:       map[string]any{field: src.ID, "source_line": line.Line, "source_unit": u},
					UnitPrice:    line.UnitNet,
					Currency:     src.Currency,
					Replay:       src.Replay,
				}, now, loc)
				if err != nil {
					return nil, err
				}
			}
			out = append(out, billedTicket(ticket, line.Line))
		}
	}
	return out, nil
}

// lineTicketTypes maps each line that sells admissions to its ticket type.
func (s *Service) lineTicketTypes(ctx context.Context, lines []plugincaps.BillingLine) (map[int]string, error) {
	out := map[int]string{}
	var products []any
	for _, line := range lines {
		switch {
		case line.TicketTypeID != "":
			out[line.Line] = line.TicketTypeID
		case line.ProductID != "" && line.AppointmentID == "":
			products = append(products, line.ProductID)
		}
	}
	if len(products) == 0 {
		return out, nil
	}
	byProduct := map[string]string{}
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.deps.CRUD.List(ctx, "TicketType", map[string]any{"product_id": map[string]any{"$in": products}}, pageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if conv.ToBool(row["archived"]) {
				continue
			}
			byProduct[strings.TrimSpace(conv.AsString(row["product_id"]))] = conv.AsString(row["id"])
		}
		if int32(len(rows)) < pageSize {
			break
		}
	}
	for _, line := range lines {
		if _, named := out[line.Line]; named || line.AppointmentID != "" {
			continue
		}
		if id, ok := byProduct[line.ProductID]; ok && id != "" {
			out[line.Line] = id
		}
	}
	return out, nil
}

// sourceTickets lists every ticket a document billed, in line and unit order.
func (s *Service) sourceTickets(ctx context.Context, field, id string) ([]map[string]any, error) {
	const page = 500
	var out []map[string]any
	for offset := int32(0); ; offset += page {
		rows, _, err := s.deps.CRUD.List(ctx, "IssuedTicket", map[string]any{field: id}, page, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < page {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		li, lj := ticketInt(out[i]["source_line"]), ticketInt(out[j]["source_line"])
		if li != lj {
			return li < lj
		}
		return ticketInt(out[i]["source_unit"]) < ticketInt(out[j]["source_unit"])
	})
	return out, nil
}

// ReverseSource gives back units of the document's tickets: unused ones are
// voided (their seats return to the ticket type) and marked refunded under
// rev.Ref; a ticket the event's cancellation voided is marked refunded. A
// used (checked-in) ticket cannot be given back.
func (s *Service) ReverseSource(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	field, err := sourceField(src)
	if err != nil {
		return err
	}
	if _, err := s.inventoryPort(ctx); err != nil {
		return err
	}
	tickets, err := s.lockedSourceTickets(ctx, field, src.ID)
	if err != nil || len(tickets) == 0 {
		return err
	}
	candidates, err := s.reversalCandidates(ctx, tickets, rev)
	if err != nil || len(candidates) == 0 {
		return err
	}
	var unused, used []map[string]any
	for _, t := range candidates {
		if strings.TrimSpace(conv.AsString(t["refund_ref"])) != "" {
			continue
		}
		if statusOf(t) == "checked_in" {
			used = append(used, t)
		} else {
			unused = append(unused, t)
		}
	}
	take := unused
	if rev.Quantity > 0 {
		want := int(math.Round(rev.Quantity))
		if want <= 0 || math.Abs(rev.Quantity-float64(want)) > quantityEpsilon {
			return apperr.Validation("event tickets must be returned in whole units")
		}
		if want > len(unused) {
			return apperr.Validation(fmt.Sprintf("only %d of those event tickets are unused; a ticket that was used at the door can't be given back", len(unused)))
		}
		take = unused[len(unused)-want:]
	} else if len(used) > 0 {
		return apperr.Validation(fmt.Sprintf("%d of its event tickets were already used at the door and can't be given back", len(used)))
	}
	reason := strings.TrimSpace(rev.Reason)
	if reason == "" {
		reason = "given back"
	}
	now := s.deps.Now(ctx).UTC().Format(time.RFC3339Nano)
	for _, t := range take {
		id := conv.AsString(t["id"])
		if statusOf(t) == "issued" && !conv.ToBool(t["voided"]) {
			if _, err := s.deps.CRUD.Void(ctx, "IssuedTicket", id, reason); err != nil {
				return err
			}
		}
		row, err := s.deps.CRUD.Update(ctx, "IssuedTicket", id, map[string]any{"refund_ref": rev.Ref, "refunded_at": now})
		if err != nil {
			return err
		}
		if err := crud.PublishUpdated(ctx, "IssuedTicket", id, t, row); err != nil {
			return err
		}
	}
	return nil
}

// Include refunded tickets to distinguish a repeat refund from a return of
// an unrelated item on the same document.
func (s *Service) reversalCandidates(ctx context.Context, tickets []map[string]any, rev plugincaps.BillingReversal) ([]map[string]any, error) {
	var productTypes map[string]bool
	if rev.Line == nil && strings.TrimSpace(rev.ProductID) != "" {
		productTypes = map[string]bool{}
		productID := strings.TrimSpace(rev.ProductID)
		for offset := int32(0); ; offset += 100 {
			rows, _, err := s.deps.CRUD.List(ctx, "TicketType", map[string]any{"product_id": productID, "include_archived": true}, 100, offset)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				productTypes[conv.AsString(row["id"])] = true
			}
			if len(rows) < 100 {
				break
			}
		}
	}
	var out []map[string]any
	for _, t := range tickets {
		if rev.Line != nil && ticketInt(t["source_line"]) != *rev.Line {
			continue
		}
		if productTypes != nil && !productTypes[conv.AsString(t["ticket_type_id"])] {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// UndoReversal refuses to undo a reversal that gave tickets back: a voided
// ticket's seat may be sold again, so it cannot be reinstated.
func (s *Service) UndoReversal(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	field, err := sourceField(src)
	if err != nil || strings.TrimSpace(rev.Ref) == "" {
		return err
	}
	n, err := s.deps.CRUD.Count(ctx, "IssuedTicket", map[string]any{field: src.ID, "refund_ref": rev.Ref})
	if err != nil {
		return err
	}
	if n > 0 {
		return apperr.Validation(fmt.Sprintf("this gave back %d event tickets, which were voided; a voided ticket can't be reinstated", n))
	}
	return nil
}

func (s *Service) lockedSourceTickets(ctx context.Context, field, id string) ([]map[string]any, error) {
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, "IssuedTicket", map[string]any{field: id}, 10000, 0)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rows, func(i, j int) bool {
		li, lj := ticketInt(rows[i]["source_line"]), ticketInt(rows[j]["source_line"])
		if li != lj {
			return li < lj
		}
		return ticketInt(rows[i]["source_unit"]) < ticketInt(rows[j]["source_unit"])
	})
	return rows, nil
}

// billingRefusal names the document a billed ticket must be given back on.
func billingRefusal(ticket map[string]any) error {
	if id := strings.TrimSpace(conv.AsString(ticket["invoice_id"])); id != "" {
		return apperr.Validation("This ticket was billed on an invoice. Credit it on the invoice to void it and refund the customer.").
			WithDetails(map[string]any{"reason": "billed", "invoice_id": id})
	}
	if id := strings.TrimSpace(conv.AsString(ticket["sale_id"])); id != "" {
		return apperr.Validation("This ticket was sold at the till. Return it at the till to void it and refund the customer.").
			WithDetails(map[string]any{"reason": "billed", "sale_id": id})
	}
	return nil
}

func (s *Service) invoiceCreator() (InvoiceCreator, error) {
	if s.invoices != nil {
		return s.invoices, nil
	}
	svc := crud.Get("Invoice")
	if svc == nil {
		return nil, apperr.ServiceUnavailable("Turn the Finance app on to bill priced tickets.")
	}
	return svc, nil
}

func billedTicket(t map[string]any, line int) plugincaps.BilledItem {
	return plugincaps.BilledItem{
		ID:           conv.AsString(t["id"]),
		Code:         conv.AsString(t["ticket_code"]),
		Name:         conv.AsString(t["name"]),
		TicketTypeID: conv.AsString(t["ticket_type_id"]),
		EventID:      conv.AsString(t["event_id"]),
		Line:         line,
	}
}

func ticketInt(v any) int {
	f, _ := conv.AsFloat64(v)
	return int(f)
}

func statusOf(t map[string]any) string {
	if conv.ToBool(t["voided"]) {
		return "voided"
	}
	return strings.ToLower(strings.TrimSpace(conv.AsString(t["status"])))
}
