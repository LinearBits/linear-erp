package service

import (
	"context"
	"strings"

	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var ticketStatusRule = entityplugin.StatusRule{
	Allowed: ticketstypes.Statuses,
	Message: "invalid ticket status",
}

var ticketCommentStatuses = []string{"active", "archived"}

var ticketRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "subject", Message: "ticket subject is required"},
}
var ticketCommentRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "ticket_id", Message: "ticket_id is required"},
	{Field: "body", Message: "ticket comment body is required"},
}

func NormalizeTicketCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, ticketRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizePriority(data); err != nil {
		return err
	}
	if err := normalizeContactEmail(data); err != nil {
		return err
	}
	if err := requireOpenOnCreate(data); err != nil {
		return err
	}
	rule := ticketStatusRule
	rule.Default = "open"
	return entityplugin.NormalizeStatusRule(data, rule, false)
}

// NormalizeNewTicket validates a new ticket and gives it the company's next
// ticket number.
func (s *Service) NormalizeNewTicket(ctx context.Context, data map[string]any) error {
	if err := NormalizeTicketCreate(ctx, data); err != nil {
		return err
	}
	return docnumber.Assign(ctx, s.deps.DB, data, ticketstypes.NumberField, ticketstypes.NumberSeries, ticketstypes.NumberPrefix)
}

func NormalizeTicketUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, ticketRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizePriority(data); err != nil {
		return err
	}
	if err := normalizeContactEmail(data); err != nil {
		return err
	}
	// A lifecycle persist includes the new status. Generic writes have already
	// had status stripped, so accepting a known status here does not open a bypass.
	return entityplugin.NormalizeStatusRule(data, ticketStatusRule, true)
}

// NormalizeTicketChange validates a change to a stored ticket and gives it the
// targets of the company's own SLA rule for what it becomes.
func (s *Service) NormalizeTicketChange(ctx context.Context, id string, data map[string]any) error {
	if err := NormalizeTicketUpdate(ctx, data); err != nil {
		return err
	}
	return s.refreshSLA(ctx, id, data)
}

// requireOpenOnCreate rejects a ticket opened already pending, resolved or closed.
// Those statuses are reached through escalate, resolve and close.
func requireOpenOnCreate(data map[string]any) error {
	rawStatus, ok := data["status"]
	if !ok || rawStatus == nil {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	if status != "" && status != "open" {
		return apperr.Validation("ticket status must be open on create; use lifecycle actions to advance")
	}
	return nil
}

// normalizeContactEmail keeps contact_email one address replies can go to, or
// empty.
func normalizeContactEmail(data map[string]any) error {
	raw, ok := data["contact_email"]
	if !ok {
		return nil
	}
	typed := strings.TrimSpace(conv.AsString(raw))
	address := mailqueue.ValidAddress(typed)
	if typed != "" && address == "" {
		return apperr.Validation("the contact email is not a valid address")
	}
	data["contact_email"] = address
	return nil
}

func normalizePriority(data map[string]any) error {
	val, ok := data["priority"]
	if !ok || val == nil {
		return nil
	}
	priority := strings.ToLower(strings.TrimSpace(conv.AsString(val)))
	if priority == "" {
		delete(data, "priority")
		return nil
	}
	for _, allowed := range ticketstypes.Priorities {
		if priority == allowed {
			data["priority"] = priority
			return nil
		}
	}
	return apperr.Validation("invalid ticket priority")
}

// NormalizeTicketCommentCreate records the caller as the comment author so a
// comment cannot be posted in another user's name; a call with no signed-in
// user names no author.
func NormalizeTicketCommentCreate(ctx context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, ticketCommentRequiredStrings, false); err != nil {
		return err
	}
	if userID := strings.TrimSpace(tenant.FromContext(ctx).UserID); userID != "" {
		data["author_id"] = userID
	} else {
		delete(data, "author_id")
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: ticketCommentStatuses, Default: "active", Message: "invalid ticket comment status"}, false)
}

// NormalizeTicketCommentUpdate keeps the author fixed; edit forms echo it back.
func NormalizeTicketCommentUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, ticketCommentRequiredStrings, true); err != nil {
		return err
	}
	delete(data, "author_id")
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: ticketCommentStatuses, Message: "invalid ticket comment status"}, true)
}
