package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// replyMailKind is the mail queue's kind of a ticket reply.
const replyMailKind = "ticket_reply"

// Delivery states of a reply (ticket_comments.email_status). The empty state is
// an internal note, or a reply from before replies were emailed.
const (
	emailQueued  = "queued"
	emailSent    = "sent"
	emailFailed  = "failed"
	emailNotSent = "not_sent"
)

// erpTicketOrigin marks the company's own tickets. Product feedback and
// platform support share the table and are answered by the host app.
const erpTicketOrigin = "erp"

func replyMailKey(commentID string) string { return replyMailKind + ":" + commentID }

// ReplyTarget says where a reply on a ticket goes: To is the customer's
// address, or empty with the Reason nothing is emailed.
type ReplyTarget struct {
	To     string `json:"to"`
	Emails bool   `json:"emails"`
	Reason string `json:"reason,omitempty"`
}

// replyTarget resolves the address from the ticket itself, then from its
// customer. The caller never names it.
func (s *Service) replyTarget(ctx context.Context, ticket map[string]any) (ReplyTarget, error) {
	if origin := trimmed(ticket["ticket_origin"]); origin != "" && origin != erpTicketOrigin {
		return ReplyTarget{Reason: "This ticket is answered from the support inbox it came in on."}, nil
	}
	if conv.ToBool(ticket["is_internal"]) {
		return ReplyTarget{Reason: "This is an internal ticket."}, nil
	}
	to := mailqueue.ValidAddress(conv.AsString(ticket["contact_email"]))
	if to == "" {
		if customerID := trimmed(ticket["customer_id"]); customerID != "" {
			customer, err := s.deps.CRUD.Get(ctx, "Customer", customerID)
			if err != nil && !apperr.IsNotFound(err) {
				return ReplyTarget{}, err
			}
			to = mailqueue.ValidAddress(conv.AsString(customer["email"]))
		}
	}
	switch {
	case to == "":
		return ReplyTarget{Reason: "There is no email address on this ticket or its customer."}, nil
	case !s.deps.Mail.Available():
		return ReplyTarget{To: to, Reason: "Email is not set up on this server."}, nil
	}
	return ReplyTarget{To: to, Emails: true}, nil
}

// TicketReplyTarget is what the reply box shows before anything is sent.
func (s *Service) TicketReplyTarget(ctx context.Context, ticketID string) (*ReplyTarget, error) {
	ticket, err := s.deps.CRUD.Get(ctx, ticketstypes.EntityTicket, strings.TrimSpace(ticketID))
	if err != nil {
		return nil, err
	}
	target, err := s.replyTarget(ctx, ticket)
	if err != nil {
		return nil, err
	}
	target.To = s.shownAddress(ctx, ticket, target.To)
	return &target, nil
}

// shownAddress is where a reply goes, as the caller's roles show it: an address
// on the ticket itself is the ticket's, any other the customer's.
func (s *Service) shownAddress(ctx context.Context, ticket map[string]any, to string) string {
	if to == mailqueue.ValidAddress(conv.AsString(ticket["contact_email"])) {
		return to
	}
	return plugincaps.ShownCustomerEmail(ctx, pluginkit.AuthorizationFromRegistry(s.deps.Registry), to)
}

// setReplyDelivery decides, before a new comment is stored, whether it is
// emailed. An internal note never gets an address.
func (s *Service) setReplyDelivery(ctx context.Context, ticket, comment map[string]any) error {
	comment["author_role"] = "operator"
	if conv.ToBool(comment["internal"]) {
		return nil
	}
	target, err := s.replyTarget(ctx, ticket)
	if err != nil {
		return err
	}
	comment["email_to"] = target.To
	if target.Emails {
		comment["email_status"] = emailQueued
		return nil
	}
	comment["email_status"], comment["email_error"] = emailNotSent, target.Reason
	return nil
}

// RecordReply runs after a comment is stored, in its transaction. A reply is
// queued for the customer and recorded on the ticket: who spoke last, how many
// replies there are, and when the first one was given. A note does neither.
func (s *Service) RecordReply(ctx context.Context, comment map[string]any) error {
	if conv.ToBool(comment["internal"]) {
		return nil
	}
	ticketID, commentID := trimmed(comment["ticket_id"]), trimmed(comment["id"])
	scope := tenant.FromContext(ctx)
	var answered map[string]any
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `UPDATE tickets t
		SET first_response_at = COALESCE(t.first_response_at, (
				SELECT min(c.created_at) FROM ticket_comments c
				WHERE c.tenant_id = t.tenant_id AND c.company_id = t.company_id AND c.ticket_id = t.id
				  AND c.internal IS NOT TRUE AND c.archived IS NOT TRUE AND c.status <> 'archived')),
			last_reply_at = now(), last_reply_role = 'operator', reply_count = t.reply_count + 1
		WHERE t.tenant_id = $1 AND t.company_id = $2 AND t.id = $3 AND t.ticket_origin = '`+erpTicketOrigin+`'
		RETURNING row_to_json(t.*)`,
		scope.TenantID, scope.CompanyID, ticketID).Scan(&answered)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return apperr.Internal("record the reply on the ticket", err)
	}
	// The first answer is news about the ticket; the comments tell of the rest.
	if conv.ToFloat64(answered["reply_count"]) == 1 {
		if err := crud.PublishUpdated(ctx, ticketstypes.EntityTicket, ticketID, nil, answered); err != nil {
			return err
		}
	}
	if trimmed(comment["email_status"]) != emailQueued {
		return nil
	}
	ticket, err := s.deps.CRUD.Get(ctx, ticketstypes.EntityTicket, ticketID)
	if err != nil {
		return err
	}
	mail, err := s.replyMail(ctx, ticket, commentID, conv.AsString(comment["body"]), trimmed(comment["email_to"]))
	if err != nil {
		return err
	}
	_, err = s.deps.Mail.Enqueue(ctx, mail)
	return err
}

func (s *Service) replyMail(ctx context.Context, ticket map[string]any, commentID, body, to string) (mailqueue.Mail, error) {
	company, err := mailqueue.LoadCompany(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return mailqueue.Mail{}, err
	}
	subject, number := trimmed(ticket["subject"]), trimmed(ticket["ticket_number"])
	line := "Re: " + subject
	details := []email.MailDetail(nil)
	if number != "" {
		line += " (" + number + ")"
		details = append(details, email.MailDetail{Label: "Your request", Value: number})
	}
	html, text, err := email.CompanyMail{
		Company: company.Name, Heading: subject, Details: details, Message: strings.TrimSpace(body),
		Outro: []string{company.AnswerLine()}, Footer: company.Signature(),
	}.Render()
	if err != nil {
		return mailqueue.Mail{}, err
	}
	return mailqueue.Mail{
		DedupeKey: replyMailKey(commentID), Kind: replyMailKind,
		EntityType: ticketstypes.EntityTicketComment, EntityID: commentID,
		To: to, FromName: company.Name, ReplyTo: company.Email, Subject: line, HTML: html, Text: text,
	}, nil
}

// ResendTicketReply emails a reply that did not reach the customer: the send
// failed, or there was no address when it was written. A reply that is on its
// way or was sent is not sent again.
func (s *Service) ResendTicketReply(ctx context.Context, commentID string) (map[string]any, error) {
	commentID = strings.TrimSpace(commentID)
	if commentID == "" {
		return nil, apperr.Validation("id is required")
	}
	var out map[string]any
	err := s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		scope := tenant.FromContext(ctx)
		var ticketID, body, status string
		var internal, archived bool
		err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT COALESCE(ticket_id, ''), COALESCE(body, ''), email_status,
				internal IS TRUE, (archived IS TRUE OR status = 'archived')
			FROM ticket_comments WHERE tenant_id = $1 AND company_id = $2 AND id = $3 FOR UPDATE`,
			scope.TenantID, scope.CompanyID, commentID).Scan(&ticketID, &body, &status, &internal, &archived)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("ticket reply", commentID)
		}
		if err != nil {
			return apperr.Internal("read the reply", err)
		}
		switch {
		case internal:
			return apperr.Validation("an internal note is never emailed")
		case archived:
			return apperr.Validation("this reply is archived")
		case status == emailQueued:
			return apperr.Conflict("this reply is already being sent")
		case status == emailSent:
			return apperr.Conflict("this reply was already sent")
		case status == "":
			return apperr.Validation("this reply was written before replies were emailed; post it again to send it")
		}
		ticket, err := s.deps.CRUD.Get(ctx, ticketstypes.EntityTicket, ticketID)
		if err != nil {
			return err
		}
		target, err := s.replyTarget(ctx, ticket)
		if err != nil {
			return err
		}
		if !target.Emails {
			return apperr.Validation(target.Reason)
		}
		// Written afresh: the reply may have been corrected since it failed.
		mail, err := s.replyMail(ctx, ticket, commentID, body, target.To)
		if err != nil {
			return err
		}
		if _, err := s.deps.Mail.Schedule(ctx, mail); err != nil {
			return err
		}
		if err := s.setDelivery(ctx, commentID, emailQueued, "", target.To); err != nil {
			return err
		}
		out = map[string]any{"id": commentID, "email_status": emailQueued, "email_to": s.shownAddress(ctx, ticket, target.To)}
		return nil
	})
	return out, err
}

func (s *Service) setDelivery(ctx context.Context, commentID, status, reason, to string) error {
	scope := tenant.FromContext(ctx)
	var reply map[string]any
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `UPDATE ticket_comments
		SET email_status = $4, email_error = $5, email_to = COALESCE(NULLIF($6, ''), email_to),
			email_sent_at = CASE WHEN $4 = 'sent' THEN now() ELSE email_sent_at END
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3
		RETURNING row_to_json(ticket_comments.*)`,
		scope.TenantID, scope.CompanyID, commentID, status, reason, to).Scan(&reply)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperr.Internal("record the delivery of the reply", err)
	}
	return crud.PublishUpdated(ctx, ticketstypes.EntityTicketComment, commentID, nil, reply)
}

const publicTicketCommentFilter = `c.tenant_id = t.tenant_id AND c.company_id = t.company_id AND c.ticket_id = t.id
	AND c.internal IS NOT TRUE AND c.archived IS NOT TRUE AND c.status NOT IN ('archived', 'voided')`

func (s *Service) recomputeTicketReplies(ctx context.Context, ticketID string) (map[string]any, error) {
	if s.deps.DB == nil || ticketID == "" {
		return nil, nil
	}
	scope := tenant.FromContext(ctx)
	var answered map[string]any
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `UPDATE tickets t
		SET first_response_at = (
				SELECT min(c.created_at) FROM ticket_comments c WHERE `+publicTicketCommentFilter+`),
			last_reply_at = (
				SELECT max(c.created_at) FROM ticket_comments c WHERE `+publicTicketCommentFilter+`),
			last_reply_role = COALESCE((
				SELECT COALESCE(NULLIF(c.author_role, ''), 'operator')
				FROM ticket_comments c
				WHERE `+publicTicketCommentFilter+`
				ORDER BY c.created_at DESC, c.id DESC LIMIT 1
			), ''),
			reply_count = COALESCE((
				SELECT count(*)::int FROM ticket_comments c WHERE `+publicTicketCommentFilter+`
			), 0)
		WHERE t.tenant_id = $1 AND t.company_id = $2 AND t.id = $3 AND t.ticket_origin = '`+erpTicketOrigin+`'
		RETURNING row_to_json(t.*)`,
		scope.TenantID, scope.CompanyID, ticketID).Scan(&answered)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Internal("record the reply on the ticket", err)
	}
	return answered, nil
}

// SyncReplyOnCommentUpdate keeps ticket reply counters aligned when a comment is
// toggled between public reply and internal note, archived, or restored.
func (s *Service) SyncReplyOnCommentUpdate(ctx context.Context, id string, data map[string]any) error {
	if s.deps.DB == nil {
		return nil
	}
	if _, hasInternal := data["internal"]; !hasInternal {
		if _, hasStatus := data["status"]; !hasStatus {
			if _, hasArchived := data["archived"]; !hasArchived {
				return nil
			}
		}
	}
	ticketID := trimmed(data["ticket_id"])
	if ticketID == "" && s.deps.CRUD != nil {
		row, err := s.deps.CRUD.Get(ctx, ticketstypes.EntityTicketComment, id)
		if err != nil {
			return err
		}
		ticketID = trimmed(row["ticket_id"])
	}
	answered, err := s.recomputeTicketReplies(ctx, ticketID)
	if err != nil || answered == nil {
		return err
	}
	return crud.PublishUpdated(ctx, ticketstypes.EntityTicket, ticketID, nil, answered)
}

// SyncReplyOnCommentLifecycle updates ticket reply counters after a comment is
// archived, unarchived, voided, restored, or deleted.
func (s *Service) SyncReplyOnCommentLifecycle(ctx context.Context, id, action string, row map[string]any) error {
	if s.deps.DB == nil {
		return nil
	}
	ticketID := trimmed(row["ticket_id"])
	if ticketID == "" && action != "delete" && s.deps.CRUD != nil {
		stored, err := s.deps.CRUD.Get(ctx, ticketstypes.EntityTicketComment, id)
		if err != nil {
			return err
		}
		ticketID = trimmed(stored["ticket_id"])
	}
	answered, err := s.recomputeTicketReplies(ctx, ticketID)
	if err != nil || answered == nil {
		return err
	}
	return crud.PublishUpdated(ctx, ticketstypes.EntityTicket, ticketID, nil, answered)
}

// replyStillWanted stops a reply that was archived or turned into a note
// while it waited for the mail server.
func (s *Service) replyStillWanted(ctx context.Context, m mailqueue.Stored) (bool, error) {
	var wanted bool
	err := s.deps.DB.QueryRow(ctx, `SELECT internal IS NOT TRUE AND archived IS NOT TRUE AND status NOT IN ('archived', 'voided')
		FROM ticket_comments WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
		m.TenantID, m.CompanyID, m.EntityID).Scan(&wanted)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return wanted, err
}

func (s *Service) replySettled(ctx context.Context, m mailqueue.Stored, outcome mailqueue.Outcome) error {
	switch outcome.Status {
	case mailqueue.StatusSent:
		return s.setDelivery(ctx, m.EntityID, emailSent, "", "")
	case mailqueue.StatusFailed:
		return s.setDelivery(ctx, m.EntityID, emailFailed, outcome.Reason, "")
	default:
		return s.setDelivery(ctx, m.EntityID, emailNotSent, "The reply was taken back before it was sent.", "")
	}
}

// RegisterMail connects the ticket replies in the mail queue to their comments.
func (s *Service) RegisterMail() {
	s.deps.Mail.Handle(replyMailKind, mailqueue.Handler{StillWanted: s.replyStillWanted, Settled: s.replySettled})
}
