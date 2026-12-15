package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	ticketingtypes "github.com/LinearBits/linear-erp/internal/modules/ticketing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// An issued ticket is sold as issued, becomes checked_in when redeemed and
// voided when the sale is voided (which returns its unit to the ticket type).
var issuedTicketStatuses = ticketingtypes.IssuedTicketStatuses

var ticketTypeRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "event_id", Message: "event_id is required"},
	{Field: "name", Message: "ticket type name is required"},
}
var issuedTicketRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "ticket_type_id", Message: "ticket_type_id is required"},
	{Field: "event_id", Message: "event_id is required"},
	{Field: "ticket_code", Message: "ticket_code is required"},
}

func NormalizeTicketTypeCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, ticketTypeRequiredStrings, false); err != nil {
		return err
	}
	delete(data, "quantity_adjustment")
	if err := normalizeTicketTypeFields(data, true); err != nil {
		return err
	}
	return normalizeTicketTypeStatus(data)
}

// NormalizeTicketTypeUpdate never writes quantity_available from the patch:
// the edit form re-sends the value it loaded, which is stale once a ticket
// has been sold or voided since. Availability changes only by issuing and
// voiding tickets, or by an explicit quantity_adjustment (a signed delta
// applied to the locked row in ValidateTicketTypeUpdate).
func NormalizeTicketTypeUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, ticketTypeRequiredStrings, true); err != nil {
		return err
	}
	delete(data, "quantity_available")
	if err := normalizeTicketTypeFields(data, false); err != nil {
		return err
	}
	raw := data["quantity_adjustment"]
	delete(data, "quantity_adjustment")
	if text, isText := raw.(string); isText {
		if text = strings.TrimSpace(text); text == "" {
			raw = nil
		} else if n, err := strconv.Atoi(text); err == nil {
			raw = n
		}
	}
	if raw != nil {
		delta, ok := conv.AsWholeInt(raw)
		if !ok {
			return apperr.Validation("quantity_adjustment must be a whole number")
		}
		if delta != 0 {
			data["quantity_available"] = quantityAdjustment(delta)
		}
	}
	return normalizeTicketTypeStatusUpdate(data)
}

// quantityAdjustment marks a pending signed change to quantity_available; it
// is resolved against the locked row before the update is written.
type quantityAdjustment int

// normalizeTicketTypeFields validates the fields present in data: a
// non-negative price, a whole non-negative quantity, an ISO currency and
// parseable sales bounds.
func normalizeTicketTypeFields(data map[string]any, isCreate bool) error {
	if err := entityplugin.NormalizeNonNegativeFloat(data, "price"); err != nil {
		return err
	}
	if v, ok := data["quantity_available"]; ok && v != nil {
		qty, ok := conv.AsWholeInt(v)
		if !ok {
			return apperr.Validation("quantity_available must be a whole number")
		}
		if qty < 0 {
			return apperr.Validation("quantity_available cannot be negative")
		}
		data["quantity_available"] = qty
	} else if isCreate {
		data["quantity_available"] = 0
	}
	if isCreate && strings.TrimSpace(conv.AsString(data["currency"])) == "" {
		// The insert trigger fills in the company's currency.
		delete(data, "currency")
	}
	if err := entityplugin.NormalizeCurrency(data, false); err != nil {
		return err
	}
	for _, field := range []string{"sales_start", "sales_end"} {
		if _, err := parseTicketTime(data[field], field); err != nil {
			return err
		}
	}
	return nil
}

func NormalizeIssuedTicketCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, issuedTicketRequiredStrings, false); err != nil {
		return err
	}
	if err := requireIssuedOnCreate(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: issuedTicketStatuses, Default: "issued", Message: "invalid issued ticket status"}, false)
}

// requireIssuedOnCreate rejects a ticket opened already checked in or voided.
// Check-in is redeemTicket; void is the repository void path.
func requireIssuedOnCreate(data map[string]any) error {
	rawStatus, ok := data["status"]
	if !ok || rawStatus == nil {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	if status != "" && status != "issued" {
		return apperr.Validation("issued ticket status must be issued on create; use redeem to check in")
	}
	return nil
}

func NormalizeIssuedTicketUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, issuedTicketRequiredStrings, true); err != nil {
		return err
	}
	return normalizeIssuedTicketStatusUpdate(data)
}

var ticketTypeStatuses = []string{"active", "inactive"}

func normalizeTicketTypeStatus(data map[string]any) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: ticketTypeStatuses, Default: "active", Message: "invalid ticket type status"}, false)
}

func normalizeTicketTypeStatusUpdate(data map[string]any) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: ticketTypeStatuses, Default: "", Message: "invalid ticket type status"}, true)
}

func normalizeIssuedTicketStatusUpdate(data map[string]any) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: issuedTicketStatuses, Default: "", Message: "invalid issued ticket status"}, true)
}

// ValidateTicketTypeCreate runs on the normalized create document: the sales
// window must be ordered and the event must exist in the company.
func (s *Service) ValidateTicketTypeCreate(ctx context.Context, data map[string]any) error {
	if err := checkSalesWindowOrder(data); err != nil {
		return err
	}
	port := s.deps.CRUD
	return requireLiveEvent(ctx, port, strings.TrimSpace(conv.AsString(data["event_id"])))
}

// ValidateTicketTypeUpdate runs on the merged (stored + patch) document. A
// type that already has issued tickets cannot move to another event.
func (s *Service) ValidateTicketTypeUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := checkSalesWindowOrder(data); err != nil {
		return err
	}
	port := s.deps.CRUD
	if delta, ok := data["quantity_available"].(quantityAdjustment); ok {
		if err := applyQuantityAdjustment(ctx, port, id, int(delta), data); err != nil {
			return err
		}
	}
	stored, err := port.Get(ctx, "TicketType", id)
	if err != nil {
		return err
	}
	before := strings.TrimSpace(conv.AsString(stored["event_id"]))
	after := strings.TrimSpace(conv.AsString(data["event_id"]))
	if before == after {
		return nil
	}
	if err := requireLiveEvent(ctx, port, after); err != nil {
		return err
	}
	if n, err := port.Count(ctx, "IssuedTicket", map[string]any{"ticket_type_id": id}); err != nil {
		return err
	} else if n > 0 {
		return apperr.Conflict("ticket type already has issued tickets and cannot move to another event")
	}
	return nil
}

// applyQuantityAdjustment locks the ticket type row (serializing with ticket
// issuing) and turns the delta into the new absolute quantity.
func applyQuantityAdjustment(ctx context.Context, port plugincaps.CRUDPort, id string, delta int, data map[string]any) error {
	rows, _, err := port.ListForUpdate(ctx, "TicketType", map[string]any{"id": id}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0] == nil {
		return apperr.NotFound("TicketType", id)
	}
	current, _ := conv.AsWholeInt(rows[0]["quantity_available"])
	next := current + delta
	if next < 0 {
		return apperr.Validation("quantity_adjustment would make quantity_available negative")
	}
	data["quantity_available"] = next
	return nil
}

// BeforeDeleteTicketType keeps a type that issued tickets reference.
func (s *Service) BeforeDeleteTicketType(ctx context.Context, id string) error {
	port := s.deps.CRUD
	n, err := port.Count(ctx, "IssuedTicket", map[string]any{"ticket_type_id": id})
	if err != nil {
		return err
	}
	if n > 0 {
		return apperr.Conflict("ticket type has issued tickets; set it inactive instead of deleting it")
	}
	return nil
}

func requireLiveEvent(ctx context.Context, port plugincaps.CRUDPort, eventID string) error {
	if eventID == "" {
		return apperr.Validation("event_id is required")
	}
	event, err := port.Get(ctx, "Event", eventID)
	if err != nil || event == nil {
		return apperr.Validation("event " + eventID + " was not found")
	}
	if conv.ToBool(event["archived"]) || conv.ToBool(event["voided"]) {
		return apperr.Validation("event " + eventID + " is archived or voided")
	}
	return nil
}

// checkSalesWindowOrder compares the bounds under the whole-day rule, so a
// one-day window (same date for start and end) is valid.
func checkSalesWindowOrder(data map[string]any) error {
	start, err := parseTicketTime(data["sales_start"], "sales_start")
	if err != nil {
		return err
	}
	end, err := parseTicketTime(data["sales_end"], "sales_end")
	if err != nil {
		return err
	}
	if start != nil && end != nil &&
		validitywindow.End(*end, time.UTC).Before(validitywindow.Start(*start, time.UTC)) {
		return apperr.Validation("sales_end must be on or after sales_start")
	}
	return nil
}

var ticketTimeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999-07",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999-07",
	"2006-01-02 15:04:05.999999999",
	time.DateOnly,
}

// parseTicketTime reads a timestamp value (offset-less text is UTC, a
// date-only value is that day's UTC midnight); nil or blank is nil.
func parseTicketTime(v any, field string) (*time.Time, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		if t.IsZero() {
			return nil, nil
		}
		return &t, nil
	case *time.Time:
		if t == nil || t.IsZero() {
			return nil, nil
		}
		out := *t
		return &out, nil
	case string:
		raw := strings.TrimSpace(t)
		if raw == "" {
			return nil, nil
		}
		for _, layout := range ticketTimeLayouts {
			if parsed, err := time.Parse(layout, raw); err == nil {
				return &parsed, nil
			}
		}
	}
	return nil, apperr.Validation(field + " must be a valid date-time")
}
