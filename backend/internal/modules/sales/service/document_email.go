package service

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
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
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// EmailSalesDocumentRequest sends one quotation, sales order or issued sales
// invoice (or credit note) to the customer, or a customer's statement
// (document "statement", ID the customer, over PeriodFrom..PeriodTo). To holds
// one or more addresses and defaults to the people who get the customer's
// invoices (for an invoice or a statement), else to the customer's own address.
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
	// NotDelivered are the addresses the mail server refused while it took others.
	NotDelivered string `json:"not_delivered,omitempty"`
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
	letter, err := s.draftDocumentEmail(ctx, doc, id, documentMail{to: req.To}, func(ctx context.Context, row map[string]any) bool {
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
			s.dropMailLink(ctx, letter.link)
			return nil, err
		}
	}
	if doc.entity == entityQuotation && letter.status() == quotationDraft {
		if err := s.askToSendQuotation(ctx, letter.row); err != nil {
			s.dropMailLink(ctx, letter.link)
			return nil, err
		}
	}
	var reached []string
	if doc.entity == "Invoice" {
		reached, err = s.sendInvoiceByHand(ctx, letter)
	} else {
		reached, err = s.sendDocumentEmail(ctx, letter, "")
	}
	if len(reached) == 0 {
		s.dropMailLink(ctx, letter.link)
		return nil, err
	}
	out := &EmailSalesDocumentResponse{Status: "sent", Number: letter.paper.Number, DocumentStatus: letter.status()}
	out.addressed(letter.to, reached, func(to string) string {
		if typed {
			return to
		}
		return plugincaps.ShownCustomerEmail(ctx, authz, to)
	})
	if doc.entity == entityQuotation && out.DocumentStatus == quotationDraft {
		s.markQuotationSent(ctx, letter, out)
	}
	return out, nil
}

// addressed says who got the mail and who did not, as shown lets the caller read it.
func (r *EmailSalesDocumentResponse) addressed(to, reached []string, shown func(string) string) {
	r.To = shown(strings.Join(reached, ", "))
	missed := slices.DeleteFunc(slices.Clone(to), func(address string) bool { return slices.Contains(reached, address) })
	r.NotDelivered = shown(strings.Join(missed, ", "))
}

// documentEmail is a document ready to send: as it stood under its row lock,
// checked and rendered.
type documentEmail struct {
	kind          paperKind
	row           map[string]any
	paper         *paper
	to            []string
	subject, html string
	// link opens the document from the email; nil while links are off.
	link *mailLink
	// attachXML sends the electronic form of an invoice beside its PDF.
	attachXML bool
}

// documentMail is where a document goes: to, or where the customer has such
// documents sent when that is empty. key names an email that is tried until it
// goes, "" one that is sent once.
type documentMail struct{ to, key string }

func (l *documentEmail) id() string     { return conv.AsString(l.row["id"]) }
func (l *documentEmail) status() string { return strings.ToLower(conv.AsString(l.row["status"])) }

// draftDocumentEmail reads the document under its row lock, checks that it may
// be sent and renders its email. may is
// whether the caller's roles let them act on this document; nil for a send the
// company set up, which no person makes.
func (s *DefaultService) draftDocumentEmail(ctx context.Context, doc paperKind, id string, mail documentMail, may func(ctx context.Context, row map[string]any) bool) (*documentEmail, error) {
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
				if err := s.refuseQuotationPrices(txCtx, out.row); err != nil {
					return err
				}
			}
		}
		to := strings.TrimSpace(mail.to)
		if to == "" {
			to, err = s.customerAddresses(txCtx, conv.AsString(out.row["customer_id"]), doc.entity == "Invoice")
			if err != nil {
				return err
			}
		}
		if out.to, err = documentRecipients(to); err != nil {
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
		link, err := s.documentLink(txCtx, doc.document(), out.row)
		if err != nil {
			return err
		}
		if out.link, err = s.linkForMail(txCtx, link, strings.Join(out.to, ", "), mail.key); err != nil {
			return err
		}
		body := documents.Email{Totals: out.paper.settled}
		if out.link != nil {
			body.Button, body.Until = out.link.email.Button, out.link.email.Until
		}
		out.html, err = out.paper.HTML(body)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// sendDocumentEmail sends the email with the document's PDF and returns the
// addresses it went to. key names the email, so that asking for the same one
// again does not send it twice.
//
// The mail goes out between two short transactions, never inside one: a slow
// mail server used to hold the document's row lock (and a pooled connection)
// for the whole send, so a payment or a confirmation of it waited.
func (s *DefaultService) sendDocumentEmail(ctx context.Context, letter *documentEmail, key string) ([]string, error) {
	pdf, err := s.sentCopy(ctx, letter.kind, letter.row)
	if err != nil {
		return nil, err
	}
	firstTime := pdf == nil
	if firstTime {
		if pdf, err = s.drawPaper(ctx, letter.paper); err != nil {
			return nil, err
		}
	}
	attachments := []email.Attachment{pdf.Attachment()}
	if letter.attachXML {
		file, err := s.electronicInvoice(ctx, letter.id(), firstTime)
		if err != nil {
			return nil, err
		}
		attachments = append(attachments, email.Attachment{Filename: file.Name, ContentType: file.ContentType, Content: file.Content})
	}
	reached, err := email.SendEach(ctx, s.mailer.SendAsCompany, email.Message{
		FromName: letter.paper.Seller.Name, ReplyTo: letter.paper.Seller.Email,
		Subject: letter.subject, HTML: letter.html, Attachments: attachments, IdempotencyKey: key,
	}, letter.to)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.document.email_failed",
			slog.String("document", letter.kind.title), slog.String("id", letter.id()),
			slog.Int("addresses", len(letter.to)), slog.Int("reached", len(reached)), logging.ErrorAttr(err))
		err = email.DeliveryFailed(err)
	}
	if len(reached) > 0 && letter.kind.entity == "Invoice" {
		s.keepSentInvoice(context.WithoutCancel(ctx), letter.id(), pdf)
	}
	return reached, err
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

// askToSendQuotation puts the draft to the company's rule on the status of a
// quotation before its email leaves, which makes it sent. The transaction is
// undone: what is kept as decided is the move that follows.
func (s *DefaultService) askToSendQuotation(ctx context.Context, draft map[string]any) error {
	rules, hook := crud.DefaultRegistry().Rules(), rulehooks.Record(entityQuotation, rulehooks.Status)
	if live, err := rules.Has(ctx, hook); err != nil || !live {
		return err
	}
	sent := maps.Clone(draft)
	sent["status"] = "sent"
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		_, err := rules.Ask(txCtx, hook, rulehooks.Subject{
			Record: sent, Before: draft, Changed: []string{"status"}, OldStatus: quotationDraft, NewStatus: "sent",
		})
		return cmp.Or(err, errOnlyAsked)
	})
	if errors.Is(err, errOnlyAsked) {
		return nil
	}
	return err
}

// markQuotationSent moves the draft quotation that went out to sent, unless
// someone moved it on meanwhile. The customer has it either way: a status that
// cannot move is logged rather than failing a send that happened, because a
// retry would mail it twice.
func (s *DefaultService) markQuotationSent(ctx context.Context, letter *documentEmail, out *EmailSalesDocumentResponse) {
	id, revision := letter.id(), conv.ToTime(letter.row["updated_at"])
	mark := func(txCtx context.Context, _ db.Tx) error {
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
	}
	err := s.withTx(ctx, mark)
	if rulehooks.IsRefusal(err) {
		// The rule let it go a moment ago, and it is gone.
		err = s.withTx(rulehooks.Settled(ctx), mark)
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.document.email_status_failed",
			slog.String("document", letter.kind.title), slog.String("id", id), logging.ErrorAttr(err))
	}
}

// customerAddresses is where the document's customer is written to: for an
// invoice the people who get their invoices, else the customer's own address.
func (s *DefaultService) customerAddresses(ctx context.Context, customerID string, invoices bool) (string, error) {
	if strings.TrimSpace(customerID) == "" || s.customerLookup == nil {
		return "", apperr.Validation("the document has no customer; enter an address to send it to")
	}
	customer, err := s.customerLookup.GetCustomer(ctx, customerID)
	if err != nil {
		return "", err
	}
	var to []string
	if customer != nil {
		if to = []string{strings.TrimSpace(customer.Email)}; invoices {
			if to, err = pluginkit.InvoiceAddresses(ctx, s.deps.Registry, customerID, customer.Email); err != nil {
				return "", err
			}
		}
	}
	if all := strings.Join(to, ", "); all != "" {
		return all, nil
	}
	return "", apperr.Validation("the customer has no email address; enter one to send it to")
}

func documentRecipients(raw string) ([]string, error) {
	to, err := email.Addresses(raw)
	if err != nil {
		return nil, apperr.Validation(err.Error())
	}
	return to, nil
}
