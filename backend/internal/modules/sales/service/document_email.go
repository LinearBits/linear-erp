package service

import (
	"bytes"
	"context"
	"html/template"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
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

// emailedDocument is what differs between the documents that can be emailed.
type emailedDocument struct {
	entity, permission, title, numberField, dateField, discountField, taxField string
}

var emailedDocuments = map[string]emailedDocument{
	"quotation":   {entityQuotation, "quotation", "Quotation", "quotation_number", "created_at", "discount_amount", "tax_amount"},
	"sales_order": {entitySalesOrder, "salesorder", "Sales order", "order_number", "order_date", "discount_amount", "tax_amount"},
	"invoice":     {"Invoice", "invoice", "Invoice", "invoice_number", "invoice_date", "discount", "tax"},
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
	doc, ok := emailedDocuments[strings.TrimSpace(req.Document)]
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
		if !authz.PassesDataScope(plugincaps.WithRecordAction(txCtx, plugincaps.ActionEdit), doc.entity, row) {
			return apperr.Forbidden("record outside data scope")
		}
		status := strings.ToLower(conv.AsString(row["status"]))
		title := doc.title
		if doc.entity == "Invoice" {
			switch conv.AsString(row["invoice_type"]) {
			case "sales":
			case "credit_note":
				title = "Credit note"
			default:
				return apperr.Validation("only a customer invoice or credit note can be emailed")
			}
			if status == "draft" {
				return apperr.Conflict("issue the invoice before emailing it")
			}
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
		body, number, err := s.renderSalesDocumentEmail(txCtx, doc, title, row)
		if err != nil {
			return err
		}
		out.To, out.Number, out.DocumentStatus = to, number, status
		subject, html = title+" "+number, body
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

type emailLine struct {
	Name, Quantity, Price, Discount, Amount string
}

type emailTotal struct {
	Label, Amount string
	Strong        bool
}

type emailView struct {
	Company, Title, Number, Customer, CustomerTaxID, Date, Due, DueLabel string
	Lines                                                                []emailLine
	Totals                                                               []emailTotal
	Notes                                                                string
	// Terms are the quotation's terms; Footer the company's invoice footer
	// (Settings > Sales & CRM).
	Terms, Footer string
}

var salesDocumentEmailTemplate = template.Must(template.New("doc").Parse(`<!doctype html>
<html><body style="font-family:Arial,Helvetica,sans-serif;color:#111;font-size:13px;margin:0;padding:24px">
<div style="max-width:640px;margin:0 auto">
<p style="margin:0;color:#555">{{.Company}}</p>
<h2 style="margin:4px 0 12px;font-size:18px">{{.Title}} {{.Number}}</h2>
<p style="margin:0 0 12px">{{if .Customer}}To: {{.Customer}}<br>{{end}}{{if .CustomerTaxID}}Tax ID: {{.CustomerTaxID}}<br>{{end}}Date: {{.Date}}{{if .Due}}<br>{{.DueLabel}}: {{.Due}}{{end}}</p>
<table style="width:100%;border-collapse:collapse" cellpadding="6">
<tr style="background:#f3f4f6;text-align:left"><th>Item</th><th style="text-align:right">Qty</th><th style="text-align:right">Price</th><th style="text-align:right">Discount</th><th style="text-align:right">Amount</th></tr>
{{range .Lines}}<tr style="border-bottom:1px solid #e5e7eb"><td>{{.Name}}</td><td style="text-align:right">{{.Quantity}}</td><td style="text-align:right">{{.Price}}</td><td style="text-align:right">{{.Discount}}</td><td style="text-align:right">{{.Amount}}</td></tr>
{{end}}</table>
<table style="width:100%;margin-top:12px" cellpadding="4">
{{range .Totals}}<tr><td style="text-align:right;width:80%">{{if .Strong}}<b>{{.Label}}</b>{{else}}{{.Label}}{{end}}</td><td style="text-align:right">{{if .Strong}}<b>{{.Amount}}</b>{{else}}{{.Amount}}{{end}}</td></tr>
{{end}}</table>
{{if .Notes}}<p style="margin-top:16px;white-space:pre-wrap;color:#555">{{.Notes}}</p>{{end}}
{{if .Terms}}<p style="margin:16px 0 4px;font-weight:bold">Terms</p><p style="margin:0;white-space:pre-wrap;color:#555">{{.Terms}}</p>{{end}}
{{if .Footer}}<p style="margin-top:24px;padding-top:12px;border-top:1px solid #e5e7eb;white-space:pre-wrap;color:#555;font-size:12px">{{.Footer}}</p>{{end}}
</div></body></html>`))

// renderSalesDocumentEmail renders the document's lines and totals as stored
// (the server priced and taxed them), in the company's money decimals.
func (s *DefaultService) renderSalesDocumentEmail(ctx context.Context, doc emailedDocument, title string, row map[string]any) (string, string, error) {
	companyID := conv.AsString(row["company_id"])
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return "", "", err
	}
	currency := strings.TrimSpace(conv.AsString(row["currency"]))
	if currency == "" {
		currency = strings.TrimSpace(conv.AsString(company["currency"]))
	}
	// The document's own currency sets its decimals (KWD has three).
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), companyID, currency)
	if err != nil {
		return "", "", err
	}
	d := pricing.Decimals
	money := func(v float64) string { return strings.TrimSpace(currency + " " + strconv.FormatFloat(v, 'f', d, 64)) }
	lines, err := decodeSalesDocumentLines(row["items"])
	if err != nil {
		return "", "", err
	}
	number := strings.TrimSpace(conv.AsString(row[doc.numberField]))
	view := emailView{
		Company:  conv.AsString(company["name"]),
		Title:    title,
		Number:   number,
		Customer: conv.AsString(row["customer_name"]),
		Date:     emailDate(row[doc.dateField]),
		Notes:    strings.TrimSpace(conv.AsString(row["notes"])),
	}
	if customerID := strings.TrimSpace(conv.AsString(row["customer_id"])); customerID != "" {
		customer, err := s.Repo().Get(ctx, "Customer", customerID)
		if err != nil && !apperr.IsNotFound(err) {
			return "", "", err
		}
		view.CustomerTaxID = strings.TrimSpace(conv.AsString(customer["tax_id"]))
	}
	if doc.entity == "Invoice" {
		view.Due, view.DueLabel = emailDate(row["due_at"]), "Due"
		settings, err := salessettings.Load(ctx, s.Repo(), companyID)
		if err != nil {
			return "", "", err
		}
		view.Footer = settings.InvoiceFooter
	} else if doc.entity == entityQuotation {
		view.Due, view.DueLabel = emailDate(row["valid_until"]), "Valid until"
		view.Terms = strings.TrimSpace(conv.AsString(row["terms"]))
	} else if doc.entity == entitySalesOrder {
		view.Terms = strings.TrimSpace(conv.AsString(row["terms_and_conditions"]))
	}
	for _, l := range lines {
		discount := ""
		if l.Discount > 0 {
			discount = money(l.Discount)
			if strings.EqualFold(strings.TrimSpace(l.DiscountType), "percent") {
				discount = strconv.FormatFloat(l.Discount, 'f', -1, 64) + "%"
			}
		}
		view.Lines = append(view.Lines, emailLine{
			Name:     l.ProductName,
			Quantity: strconv.FormatFloat(l.Quantity, 'f', -1, 64),
			Price:    money(l.UnitPrice),
			Discount: discount,
			Amount:   money(l.Subtotal),
		})
	}
	// The stored subtotal is already less the header discount (docpricing):
	// show the lines' amount, then the discount, so the rows add up to the total.
	discount := conv.ToFloat64(row[doc.discountField])
	view.Totals = append(view.Totals, emailTotal{Label: "Subtotal", Amount: money(conv.ToFloat64(row["subtotal"]) + math.Max(discount, 0))})
	if discount > 0 {
		view.Totals = append(view.Totals, emailTotal{Label: "Discount", Amount: "-" + money(discount)})
	}
	view.Totals = append(view.Totals,
		emailTotal{Label: "Tax", Amount: money(conv.ToFloat64(row[doc.taxField]))},
		emailTotal{Label: "Total", Amount: money(conv.ToFloat64(row["total"])), Strong: true})
	if doc.entity == "Invoice" && title == "Invoice" {
		view.Totals = append(view.Totals,
			emailTotal{Label: "Paid", Amount: money(conv.ToFloat64(row["amount_paid"]))},
			emailTotal{Label: "Balance due", Amount: money(conv.ToFloat64(row["balance_due"])), Strong: true})
	}
	var buf bytes.Buffer
	if err := salesDocumentEmailTemplate.Execute(&buf, view); err != nil {
		return "", "", apperr.Internal("render document email", err)
	}
	return buf.String(), number, nil
}

func emailDate(v any) string {
	switch t := v.(type) {
	case time.Time:
		return t.Format("2 Jan 2006")
	case *time.Time:
		if t != nil {
			return t.Format("2 Jan 2006")
		}
	case string:
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
			if parsed, err := time.Parse(layout, t); err == nil {
				return parsed.Format("2 Jan 2006")
			}
		}
		return t
	}
	return ""
}
