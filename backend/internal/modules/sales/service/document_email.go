package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/email"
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

// EmailSalesDocument sends the document as an email with its PDF. Emailing a
// draft quotation is sending it: the quotation becomes sent once the mail has
// gone (when the caller may edit quotations), so a failed send changes
// nothing. A draft invoice has no number yet and is not sent.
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
	typed := strings.TrimSpace(req.To) != ""
	letter, err := s.draftDocumentEmail(ctx, doc, id, req.To, func(ctx context.Context, row map[string]any) bool {
		return authz.PassesDataScope(plugincaps.WithRecordAction(ctx, plugincaps.ActionEdit), doc.entity, row)
	})
	if err != nil {
		return nil, err
	}
	if typed {
		var alsoPrinted []string
		if letter.attachXML {
			alsoPrinted = plugincaps.EInvoiceCustomerFields
		}
		if err := s.checkReadsPaper(ctx, doc, letter.row, alsoPrinted...); err != nil {
			return nil, err
		}
	}
	if doc.entity == "Invoice" {
		err = s.sendInvoiceByHand(ctx, letter)
	} else {
		err = s.sendDocumentEmail(ctx, letter, "")
	}
	if err != nil {
		return nil, err
	}
	out := &EmailSalesDocumentResponse{Status: "sent", To: letter.to, Number: letter.paper.Number, DocumentStatus: letter.status()}
	if !typed {
		out.To = plugincaps.ShownCustomerEmail(ctx, authz, out.To)
	}
	if doc.entity == entityQuotation && out.DocumentStatus == quotationDraft {
		s.markQuotationSent(ctx, letter, out)
	}
	return out, nil
}

// documentEmail is a document ready to send: as it stood under its row lock,
// checked and rendered.
type documentEmail struct {
	kind              paperKind
	row               map[string]any
	paper             *paper
	to, subject, html string
	// attachXML sends the electronic form of an invoice beside its PDF.
	attachXML bool
}

func (l *documentEmail) id() string     { return conv.AsString(l.row["id"]) }
func (l *documentEmail) status() string { return strings.ToLower(conv.AsString(l.row["status"])) }

// draftDocumentEmail reads the document under its row lock, checks that it may
// be sent and renders its email. to defaults to the customer's address. may is
// whether the caller's roles let them act on this document; nil for a send the
// company set up, which no person makes.
func (s *DefaultService) draftDocumentEmail(ctx context.Context, doc paperKind, id, to string, may func(ctx context.Context, row map[string]any) bool) (*documentEmail, error) {
	out := &documentEmail{kind: doc}
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port := s.Repo()
		locked, _, err := port.ListForUpdate(txCtx, doc.entity, map[string]any{"id": id}, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound(doc.entity, id)
		}
		out.row = locked[0]
		if may != nil && !may(txCtx, out.row) {
			return apperr.Forbidden("record outside data scope")
		}
		status := out.status()
		if err := checkSalesDocument(doc, out.row); err != nil {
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
				if err := checkQuotationReady(txCtx, port, out.row, s.deps.Now(txCtx)); err != nil {
					return err
				}
			}
		}
		if to = strings.TrimSpace(to); to == "" {
			to, err = s.customerEmail(txCtx, conv.AsString(out.row["customer_id"]))
			if err != nil {
				return err
			}
		}
		if out.to, err = receiptRecipient(to); err != nil {
			return err
		}
		if out.paper, err = s.paperOf(txCtx, doc, out.row); err != nil {
			return err
		}
		out.attachXML = out.paper.attachXML
		// Emailing a draft quotation is sending it.
		out.paper.Mark = ""
		out.subject = strings.TrimSpace(out.paper.Title + " " + out.paper.Number)
		if out.paper.Seller.Name != "" {
			out.subject = out.paper.Seller.Name + ": " + out.subject
		}
		out.html, err = out.paper.HTML(documents.Email{Totals: out.paper.settled})
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// sendDocumentEmail sends the email with the document's PDF. key names the
// email, so that asking for the same one again does not send it twice.
//
// The mail goes out between two short transactions, never inside one: a slow
// mail server used to hold the document's row lock (and a pooled connection)
// for the whole send, so a payment or a confirmation of it waited.
func (s *DefaultService) sendDocumentEmail(ctx context.Context, letter *documentEmail, key string) error {
	pdf, err := s.sentCopy(ctx, letter.kind, letter.row)
	if err != nil {
		return err
	}
	firstTime := pdf == nil
	if firstTime {
		if pdf, err = s.drawPaper(ctx, letter.paper); err != nil {
			return err
		}
	}
	attachments := []email.Attachment{pdf.Attachment()}
	if letter.attachXML {
		file, err := s.electronicInvoice(ctx, letter.id(), firstTime)
		if err != nil {
			return err
		}
		attachments = append(attachments, email.Attachment{Filename: file.Name, ContentType: file.ContentType, Content: file.Content})
	}
	if err := s.mailer.SendAsCompany(ctx, email.Message{
		To: []string{letter.to}, FromName: letter.paper.Seller.Name, ReplyTo: letter.paper.Seller.Email,
		Subject: letter.subject, HTML: letter.html, Attachments: attachments, IdempotencyKey: key,
	}); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.document.email_failed",
			slog.String("document", letter.kind.title), slog.String("id", letter.id()), logging.ErrorAttr(err))
		return apperr.Internal("email delivery failed", err)
	}
	if letter.kind.entity == "Invoice" {
		s.keepSentInvoice(context.WithoutCancel(ctx), letter.id(), pdf)
	}
	return nil
}

// electronicInvoice is the XML that goes out with the invoice. The company
// asked for it on every one, so an invoice that has none is not sent.
func (s *DefaultService) electronicInvoice(ctx context.Context, invoiceID string, firstTime bool) (*plugincaps.EInvoiceFile, error) {
	maker, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.EInvoiceCapability)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.Conflict("Invoices are emailed with their electronic form, and Finance, which makes it, is switched off")
	}
	return maker.EInvoiceFile(ctx, invoiceID, firstTime)
}

// markQuotationSent moves the draft quotation that went out to sent, unless
// someone moved it on meanwhile. The customer has it either way: a status that
// cannot move is logged rather than failing a send that happened, because a
// retry would mail it twice.
func (s *DefaultService) markQuotationSent(ctx context.Context, letter *documentEmail, out *EmailSalesDocumentResponse) {
	id, revision := letter.id(), conv.ToTime(letter.row["updated_at"])
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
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
		if !conv.ToTime(row["updated_at"]).Equal(revision) {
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
		logging.InfraEvent(ctx, slog.LevelError, "sales.document.email_status_failed",
			slog.String("document", letter.kind.title), slog.String("id", id), logging.ErrorAttr(err))
	}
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
