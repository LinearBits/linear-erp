package service

import (
	"context"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// EmailPurchaseOrderRequest names the order to email; To defaults to the
// supplier's email address.
type EmailPurchaseOrderRequest struct {
	PurchaseOrderID string `json:"purchase_order_id"`
	To              string `json:"to,omitempty"`
}

// EmailPurchaseOrderResponse says where the order went and its status now
// (an approved order becomes sent).
type EmailPurchaseOrderResponse struct {
	To     string `json:"to"`
	Number string `json:"number"`
	Status string `json:"status"`
}

// poMailer is the transactional mail sender (deps.EmailSvc).
type poMailer interface {
	Available() bool
	SendAsCompany(ctx context.Context, message email.Message) error
}

// emailableOrderStatuses are the orders a supplier may receive: approved ones
// and the ones already sent or being delivered (a copy).
var emailableOrderStatuses = map[string]bool{
	"approved": true, "sent": true, "partially_received": true,
}

// EmailPurchaseOrder emails an approved order to its supplier and marks it
// sent. The mail goes first: an order is only marked sent once it left.
func (s *DomainService) EmailPurchaseOrder(ctx context.Context, req EmailPurchaseOrderRequest) (*EmailPurchaseOrderResponse, error) {
	if err := s.authz.CheckPermission(ctx, "purchaseorder", plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.PurchaseOrderID)
	if id == "" {
		return nil, apperr.Validation("purchase_order_id is required")
	}
	var mailer poMailer
	if s.deps.EmailSvc != nil {
		mailer = s.deps.EmailSvc
	}
	if s.mailer != nil {
		mailer = s.mailer
	}
	if mailer == nil || !mailer.Available() {
		return nil, apperr.NotImplemented("Email delivery is not configured")
	}
	to := strings.TrimSpace(req.To)
	if to != "" {
		if _, err := mail.ParseAddress(to); err != nil || strings.ContainsAny(to, "\r\n") {
			return nil, apperr.Validation("enter a valid email address")
		}
	}
	// The order row is locked while the mail goes out and the status is
	// written with it: two senders cannot both mail an approved order, and
	// an order is only marked sent in the transaction the mail left in.
	var out *EmailPurchaseOrderResponse
	_, err := crud.ApplyEntityActionLocked(ctx, s.deps, crud.ApplyActionConfig{
		EntityName: types.EntityPurchaseOrder,
		CRUD:       s.deps.CRUD,
		Actions: map[string]crud.ActionFunc{
			"email": func(ctx context.Context, po map[string]any) error {
				sent, err := s.emailLockedOrder(ctx, po, mailer, to)
				if err != nil {
					return err
				}
				out = sent
				return nil
			},
		},
	}, id, "email")
	if err != nil {
		return nil, err
	}
	if to == "" && out != nil {
		out.To = plugincaps.ShownVendorEmail(ctx, s.authz, out.To)
	}
	return out, nil
}

// emailLockedOrder mails the locked order to the supplier (or the address
// asked for) and moves an approved order to sent.
func (s *DomainService) emailLockedOrder(ctx context.Context, po map[string]any, mailer poMailer, to string) (*EmailPurchaseOrderResponse, error) {
	status := strings.ToLower(conv.AsString(po["status"]))
	if !emailableOrderStatuses[status] {
		return nil, apperr.Conflict("approve the purchase order before sending it to the supplier")
	}
	supplier, err := s.deps.CRUD.Get(ctx, "Vendor", conv.AsString(po["supplier_id"]))
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if to == "" {
		to = strings.TrimSpace(conv.AsString(supplier["email"]))
	} else if err := s.checkReadsOrderPaper(ctx, po, supplier); err != nil {
		return nil, err
	}
	if to == "" {
		return nil, apperr.Validation("the supplier has no email address; add one or enter the address to send to")
	}
	addr, err := mail.ParseAddress(to)
	if err != nil || strings.ContainsAny(to, "\r\n") {
		return nil, apperr.Validation("enter a valid email address")
	}
	id := conv.AsString(po["id"])
	items, err := listPurchaseOrderItems(ctx, s.deps.CRUD, id)
	if err != nil {
		return nil, err
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", conv.AsString(po["company_id"]))
	if err != nil {
		return nil, err
	}
	paper := s.orderPaper(ctx, po, items, company, supplier)
	number := paper.Number
	html, err := paper.HTML(documents.Email{})
	if err != nil {
		return nil, err
	}
	pdf, err := paper.File()
	if err != nil {
		return nil, err
	}
	// Two people pressing "Email to supplier" at once (or one pressing it
	// twice) wait on the order's row one after the other: the second finds
	// the order just mailed to the same address and sends nothing more.
	// "Email again" a little later, or to another address, still sends.
	now := time.Now()
	if lastTo, lastAt := lastOrderEmail(po); lastTo == addr.Address && now.Sub(lastAt) < poEmailRepeatWindow && now.Sub(lastAt) >= 0 {
		return &EmailPurchaseOrderResponse{To: addr.Address, Number: number, Status: status}, nil
	}
	if err := mailer.SendAsCompany(ctx, email.Message{
		To: []string{addr.Address}, FromName: paper.Seller.Name, ReplyTo: paper.Seller.Email,
		Subject: "Purchase order " + number + " from " + conv.AsString(company["name"]), HTML: html, Attachments: []email.Attachment{pdf.Attachment()},
	}); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "purchasing.po.email_failed", slog.String("id", id), logging.ErrorAttr(err))
		return nil, apperr.Internal("email delivery failed", err)
	}
	raw := map[string]any{}
	if stored, ok := po["raw_payload"].(map[string]any); ok {
		for k, v := range stored {
			raw[k] = v
		}
	}
	raw["last_email"] = map[string]any{"to": addr.Address, "at": now.UTC().Format(time.RFC3339)}
	po["raw_payload"] = raw
	out := &EmailPurchaseOrderResponse{To: addr.Address, Number: number, Status: status}
	if status == "approved" {
		if err := s.send(ctx, po); err != nil {
			return nil, err
		}
		out.Status = strings.ToLower(conv.AsString(po["status"]))
	} else {
		// Persist last_email for re-sent orders so the duplicate-send guard holds.
		if _, err := s.deps.CRUD.Update(ctx, "PurchaseOrder", id, map[string]any{"raw_payload": raw}); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "purchasing.po.last_email_persist_failed", slog.String("id", id), logging.ErrorAttr(err))
		}
	}
	return out, nil
}

// poEmailRepeatWindow is how long a second request to mail an order to the
// address it was just mailed to counts as the same send.
const poEmailRepeatWindow = time.Minute

// lastOrderEmail reads where and when the order was last mailed
// (raw_payload.last_email); the zero time when it never was.
func lastOrderEmail(po map[string]any) (string, time.Time) {
	raw, _ := po["raw_payload"].(map[string]any)
	last, _ := raw["last_email"].(map[string]any)
	at, err := time.Parse(time.RFC3339, conv.AsString(last["at"]))
	if err != nil {
		return "", time.Time{}
	}
	return conv.AsString(last["to"]), at
}
