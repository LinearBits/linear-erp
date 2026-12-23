package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// EmailSalesDocumentRequest sends one quotation, sales order or issued sales
// invoice (or credit note) to the customer, or a customer's statement
// (document "statement", ID the customer, over PeriodFrom..PeriodTo). To
// defaults to the customer's email address.
type EmailSalesDocumentRequest struct {
	Document   string `json:"document"`
	ID         string `json:"id"`
	To         string `json:"to,omitempty"`
	PeriodFrom string `json:"period_from,omitempty"`
	PeriodTo   string `json:"period_to,omitempty"`
}

// EmailSalesDocumentResponse says where the document went and the status it
// has now (a draft quotation becomes sent).
type EmailSalesDocumentResponse struct {
	Status         string `json:"status"`
	To             string `json:"to"`
	Number         string `json:"number"`
	DocumentStatus string `json:"document_status"`
}

// EmailSalesDocument renders the document as HTML and sends it. Emailing a
// draft quotation is sending it: the quotation becomes sent once the mail has
// gone (when the caller may edit quotations), so a failed send changes
// nothing. A draft invoice has no number yet and is not sent.
//
// The mail goes out between two short transactions, never inside one: a slow
// mail server used to hold the document's row lock (and a pooled connection)
// for the whole send, so a payment or a confirmation of it waited.
func (s *DefaultService) EmailSalesDocument(ctx context.Context, req EmailSalesDocumentRequest) (*EmailSalesDocumentResponse, error) {
	id := strings.TrimSpace(req.ID)
	if strings.TrimSpace(req.Document) == "statement" {
		if id == "" {
			return nil, apperr.Validation("id is required")
		}
		req.ID = id
		return s.emailCustomerStatement(ctx, req)
	}
	doc, ok := paperKinds[strings.TrimSpace(req.Document)]
	if !ok {
		return nil, apperr.Validation("document must be quotation, sales_order, invoice or statement")
	}
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	// Sending a document to the customer is acting on it: read-only roles
	// do not.
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if err := authz.CheckPermission(ctx, doc.permission, plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	if s.mailer == nil || !s.mailer.Available() {
		return nil, apperr.NotImplemented("Email delivery is not configured")
	}
	out := &EmailSalesDocumentResponse{Status: "sent"}
	var subject, html string
	var sentRevision time.Time
	sendsDraftQuotation := false
	// The document as it stands under its row lock: checked and rendered.
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port := s.Repo()
		locked, _, err := port.ListForUpdate(txCtx, doc.entity, map[string]any{"id": id}, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound(doc.entity, id)
		}
		row := locked[0]
		status := strings.ToLower(conv.AsString(row["status"]))
		if err := checkSalesDocument(doc, row); err != nil {
			return err
		}
		if doc.entity == "Invoice" && status == "draft" {
			return apperr.Conflict("issue the invoice before emailing it")
		}
		if status == "cancelled" || status == "voided" {
			return apperr.Conflict("a " + status + " document is not emailed")
		}
		if doc.entity == entityQuotation {
			if status == "expired" {
				return apperr.Conflict("the quotation's validity period has ended")
			}
			if status == quotationDraft {
				if err := checkQuotationReady(txCtx, port, row, s.deps.Now(txCtx)); err != nil {
					return err
				}
			}
		}
		to := strings.TrimSpace(req.To)
		if to == "" {
			to, err = s.customerEmail(txCtx, conv.AsString(row["customer_id"]))
			if err != nil {
				return err
			}
		}
		if to, err = receiptRecipient(to); err != nil {
			return err
		}
		p, err := s.paperOf(txCtx, doc, row)
		if err != nil {
			return err
		}
		// Emailing a draft quotation is sending it.
		p.Mark = ""
		if html, err = p.HTML(documents.Email{Totals: p.settled}); err != nil {
			return err
		}
		out.To, out.Number, out.DocumentStatus = to, p.Number, status
		subject = strings.TrimSpace(p.Title + " " + p.Number)
		sendsDraftQuotation = doc.entity == entityQuotation && status == quotationDraft
		sentRevision = conv.ToTime(row["updated_at"])
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := s.mailer.SendRaw(ctx, out.To, subject, html); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.document.email_failed",
			slog.String("document", req.Document), slog.String("id", id), logging.ErrorAttr(err))
		return nil, apperr.Internal("email delivery failed", err)
	}
	if !sendsDraftQuotation {
		return out, nil
	}
	// The quotation went out: it is sent, unless someone moved it on meanwhile.
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port := s.Repo()
		locked, _, err := port.ListForUpdate(txCtx, entityQuotation, map[string]any{"id": id}, 1, 0)
		if err != nil || len(locked) == 0 {
			return err
		}
		row := locked[0]
		if status := strings.ToLower(conv.AsString(row["status"])); status != quotationDraft {
			out.DocumentStatus = status
			return nil
		}
		if !conv.ToTime(row["updated_at"]).Equal(sentRevision) {
			return nil
		}
		sent, err := port.Update(txCtx, entityQuotation, id, map[string]any{"status": "sent"})
		if err != nil {
			return err
		}
		if err := crud.PublishStatusChange(txCtx, entityQuotation, id, row, sent); err != nil {
			return err
		}
		out.DocumentStatus = "sent"
		return nil
	})
	if err != nil {
		// The customer has the quotation; only its status did not move. Say
		// so in the log and answer with the status it still has rather than
		// fail a send that happened (a retry would mail it twice).
		logging.InfraEvent(ctx, slog.LevelError, "sales.document.email_status_failed",
			slog.String("document", req.Document), slog.String("id", id), logging.ErrorAttr(err))
	}
	return out, nil
}

func (s *DefaultService) customerEmail(ctx context.Context, customerID string) (string, error) {
	if strings.TrimSpace(customerID) == "" || s.customerLookup == nil {
		return "", apperr.Validation("the document has no customer; enter an address to send it to")
	}
	customer, err := s.customerLookup.GetCustomer(ctx, customerID)
	if err != nil {
		return "", err
	}
	if customer == nil || strings.TrimSpace(customer.Email) == "" {
		return "", apperr.Validation("the customer has no email address; enter one to send it to")
	}
	return customer.Email, nil
}
