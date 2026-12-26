package service

import (
	"context"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

// Where paying an invoice online stands for its customer.
const (
	// onlinePayReady: it can be paid now.
	onlinePayReady = "ready"
	// onlinePayProcessing: a payment was made and its money is on the way.
	onlinePayProcessing = "processing"
	// onlinePayReceived: money arrived that is not on the invoice as usual, and
	// the company has not dealt with it yet.
	onlinePayReceived = "received"
	// onlinePayPaid: it was paid online.
	onlinePayPaid = "paid"
)

// OnlinePay is where paying an invoice online stands. It is left out when the
// invoice cannot be paid online and never was.
type OnlinePay struct {
	State string `json:"state"`
	// Amount is what a payment started now is for.
	Amount string `json:"amount,omitempty"`
	// Partly is set when some of the invoice was paid before, so Amount is the rest.
	Partly bool `json:"partly,omitempty"`
	// Last is expired or failed when the newest try took no money.
	Last string `json:"last,omitempty"`
	// At is when the money arrived.
	At *time.Time `json:"at,omitempty"`
}

var errNoOnlinePay = apperr.Conflict("This invoice cannot be paid online right now. Reload the page to see where it stands.")

// invoiceDue is what is left to pay of an invoice, and whether its state lets
// it be paid at all.
func invoiceDue(row map[string]any, companyCurrency string) (decimal.Decimal, string, bool) {
	currency := strings.ToUpper(firstNonBlankString(conv.AsString(row["currency"]), companyCurrency))
	due := decimal.NewFromFloat(conv.ToFloat64(row["balance_due"])).Round(money.MaxDecimals)
	payable := conv.AsString(row["invoice_type"]) == "sales" && due.IsPositive()
	switch strings.ToLower(conv.AsString(row["status"])) {
	case "sent", "partially_paid", "overdue":
	default:
		payable = false
	}
	return due, currency, payable
}

// onlinePay reads where paying the invoice online stands. dueText is the
// amount due as the document prints it.
func (s *DefaultService) onlinePay(ctx context.Context, row map[string]any, dueText string) (*OnlinePay, error) {
	if s.deps.OnlinePay == nil || conv.AsString(row["invoice_type"]) != "sales" {
		return nil, nil
	}
	company, err := s.Repo().Get(ctx, "Company", conv.AsString(row["company_id"]))
	if err != nil {
		return nil, err
	}
	due, currency, payable := invoiceDue(row, conv.AsString(company["currency"]))
	standing, err := s.deps.OnlinePay.Offer(ctx, onlinepay.PurposeInvoice, conv.AsString(row["id"]), due, currency)
	if err != nil {
		return nil, err
	}
	last := standing.Last
	switch {
	case standing.Open != nil && standing.Open.Status == onlinepay.StatusProcessing:
		return &OnlinePay{State: onlinePayProcessing}, nil
	case last != nil && last.Status == onlinepay.StatusNeedsReview && last.ReviewedAt == nil && last.RefundedMinor < last.AmountMinor:
		// Their money arrived and the company has not dealt with it yet: asking
		// for it again would take it twice, and saying nothing would leave the
		// payer wondering where it went.
		return &OnlinePay{State: onlinePayReceived, At: last.PaidAt}, nil
	case payable && standing.Ready && publicpage.Address(s.deps.Config, "") != "":
		out := &OnlinePay{State: onlinePayReady, Amount: dueText, Partly: conv.ToFloat64(row["amount_paid"]) > 0}
		if last != nil && (last.Status == onlinepay.StatusExpired || last.Status == onlinepay.StatusFailed) {
			out.Last = last.Status
		}
		return out, nil
	case !due.IsPositive() && last != nil && last.Status == onlinepay.StatusPaid:
		return &OnlinePay{State: onlinePayPaid, At: last.PaidAt}, nil
	}
	return nil, nil
}

// startInvoicePayment opens the provider's page to pay what is due of row.
// page is the public page the payer comes back to.
func (s *DefaultService) startInvoicePayment(ctx context.Context, row map[string]any, page string) (*onlinepay.Started, error) {
	state, err := s.onlinePay(ctx, row, "")
	if err != nil {
		return nil, err
	}
	if state == nil || state.State != onlinePayReady {
		return nil, errNoOnlinePay
	}
	company, err := s.Repo().Get(ctx, "Company", conv.AsString(row["company_id"]))
	if err != nil {
		return nil, err
	}
	due, currency, _ := invoiceDue(row, conv.AsString(company["currency"]))
	return s.deps.OnlinePay.Start(ctx, onlinepay.Order{
		Purpose: onlinepay.PurposeInvoice, ReferenceID: conv.AsString(row["id"]), Amount: due, Currency: currency,
		Description: strings.TrimSpace("Invoice " + conv.AsString(row["invoice_number"])),
		ReturnURL:   publicpage.Address(s.deps.Config, page),
	})
}

// confirmInvoicePayment asks the provider about the invoice's open payment. A
// provider that does not answer is no reason to hide the invoice: its webhook
// brings the same news.
func (s *DefaultService) confirmInvoicePayment(ctx context.Context, invoiceID string) {
	if err := s.deps.OnlinePay.Confirm(ctx, onlinepay.PurposeInvoice, invoiceID); err != nil {
		logging.LogInfraWarning(ctx, "sales.online_payment.confirm_failed", "sales.service.confirmInvoicePayment", "confirm", err)
	}
}

// PayShared opens the provider's page to pay the invoice behind a link.
func (s *DefaultService) PayShared(ctx context.Context, token string) (*onlinepay.Started, error) {
	ctx, link, err := s.openShared(ctx, token)
	if err != nil {
		return nil, err
	}
	if link.Document != "invoice" {
		return nil, errNoOnlinePay
	}
	_, row, err := s.sharedRow(ctx, link)
	if err != nil {
		return nil, err
	}
	return s.startInvoicePayment(ctx, row, "/shared")
}

// SharedPaid is the document behind a link after its reader came back from
// the provider's page: what the provider says is recorded first.
func (s *DefaultService) SharedPaid(ctx context.Context, token string) (*SharedDocument, error) {
	ctx, link, err := s.openShared(ctx, token)
	if err != nil {
		return nil, err
	}
	if link.Document == "invoice" {
		s.confirmInvoicePayment(ctx, link.EntityID)
	}
	return s.drawShared(ctx, link)
}

// PayCustomerDocument opens the provider's page to pay one of a customer's
// invoices from their own page.
func (s *DefaultService) PayCustomerDocument(ctx context.Context, customerID, document, id, page string) (any, error) {
	_, row, err := s.customerDocumentRow(ctx, customerID, document, id)
	if err != nil {
		return nil, err
	}
	if document != customerInvoices.document {
		return nil, errNoOnlinePay
	}
	return s.startInvoicePayment(ctx, row, page)
}

// CustomerDocumentPaid is CustomerDocument after the customer came back from
// the provider's page.
func (s *DefaultService) CustomerDocumentPaid(ctx context.Context, customerID, document, id string) (any, error) {
	_, row, err := s.customerDocumentRow(ctx, customerID, document, id)
	if err != nil {
		return nil, err
	}
	if document == customerInvoices.document {
		s.confirmInvoicePayment(ctx, conv.AsString(row["id"]))
	}
	return s.CustomerDocument(ctx, customerID, document, id)
}
