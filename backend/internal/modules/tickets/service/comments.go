package service

import (
	"context"
	"strings"

	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NormalizeNewTicketComment is NormalizeTicketCommentCreate for a stored
// ticket: a closed ticket takes no more replies or notes (the conversation
// continues on a new ticket).
func (s *Service) NormalizeNewTicketComment(ctx context.Context, data map[string]any) error {
	if err := NormalizeTicketCommentCreate(ctx, data); err != nil {
		return err
	}
	ticketID := strings.TrimSpace(conv.AsString(data["ticket_id"]))
	ticket, err := s.deps.CRUD.Get(ctx, ticketstypes.EntityTicket, ticketID)
	if err != nil || ticket == nil {
		return apperr.Validation("ticket " + ticketID + " was not found")
	}
	if conv.ToBool(ticket["archived"]) || conv.ToBool(ticket["voided"]) {
		return apperr.Validation("the ticket is archived; restore it before commenting")
	}
	if entityplugin.StatusOf(ticket) == "closed" {
		return apperr.Validation("the ticket is closed; open a new ticket to pick the conversation up again")
	}
	return s.setReplyDelivery(ctx, ticket, data)
}

// NormalizeTicketCommentChange is NormalizeTicketCommentUpdate for a stored
// comment. A comment stays on the ticket it was posted on, and only its
// author changes its wording or turns a reply into an internal note. A note
// never becomes a reply, and a reply that was emailed keeps the wording the
// customer got. Others may still archive it. The edit form sends the stored
// values back, so a field is a change only when it differs from the stored one.
func (s *Service) NormalizeTicketCommentChange(ctx context.Context, id string, data map[string]any) error {
	if err := NormalizeTicketCommentUpdate(ctx, data); err != nil {
		return err
	}
	_, movesTicket := data["ticket_id"]
	_, rewritesBody := data["body"]
	_, flipsInternal := data["internal"]
	if !movesTicket && !rewritesBody && !flipsInternal {
		return nil
	}
	stored, err := s.deps.CRUD.Get(ctx, ticketstypes.EntityTicketComment, id)
	if err != nil {
		return err
	}
	if movesTicket {
		if trimmed(data["ticket_id"]) != trimmed(stored["ticket_id"]) {
			return apperr.Validation("a comment stays on the ticket it was posted on")
		}
		delete(data, "ticket_id")
	}
	rewrites := rewritesBody && trimmed(data["body"]) != trimmed(stored["body"])
	flips := flipsInternal && conv.ToBool(data["internal"]) != conv.ToBool(stored["internal"])
	rewrites = rewrites || flips
	if !rewrites {
		return nil
	}
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	author := trimmed(stored["author_id"])
	if author == "" {
		author = trimmed(stored["created_by_id"])
	}
	if caller == "" || author == "" || caller != author {
		return apperr.Forbidden("only the author can change a comment's wording or who sees it")
	}
	if status := trimmed(stored["email_status"]); status == emailQueued || status == emailSent {
		return apperr.Validation("this reply was emailed to the customer; post a new reply to correct it")
	}
	if flips && conv.ToBool(stored["internal"]) {
		return apperr.Validation("an internal note stays internal; post the answer as a reply")
	}
	if flips {
		data["email_status"], data["email_error"] = "", ""
	}
	return nil
}

func trimmed(v any) string {
	return strings.TrimSpace(conv.AsString(v))
}
