package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// OnlinePaymentNotification is the type of the notice that money a customer
// paid online needs a person to look at it.
const OnlinePaymentNotification = "online_payment"

// maxOnlinePaymentNotices bounds how many people one payment tells.
const maxOnlinePaymentNotices = 25

// invoicePayments records what customers pay online for a sales invoice.
type invoicePayments struct{ s *DefaultService }

// HandleOnlineInvoicePayments makes the ledger answer for invoices paid online.
func HandleOnlineInvoicePayments(pay *onlinepay.Service, svc Service) {
	if s, ok := svc.(*DefaultService); ok {
		pay.Handle(onlinepay.PurposeInvoice, invoicePayments{s})
	}
}

// receipt is the payment both ways of recording share. One provider payment
// has one key, so it is in the books once however it got there.
func (p invoicePayments) receipt(a onlinepay.Attempt, invoice map[string]any) map[string]any {
	return map[string]any{
		"payment_type":     "receipt",
		"customer_id":      crud.Stringify(invoice["customer_id"]),
		"amount":           a.Amount.InexactFloat64(),
		"currency":         a.Currency,
		"status":           "completed",
		"payment_method":   "card",
		"paid_at":          *a.PaidAt,
		"reference_number": a.ProviderPaymentID,
		"raw_payload": map[string]any{
			"source": "online_payment", "provider": a.Provider, "attempt_id": a.ID, "invoice_id": a.ReferenceID,
		},
		paymentKeyField: "online:" + a.Provider + ":" + a.ProviderPaymentID,
	}
}

// record books money the provider has taken already. A rule of the company
// decides about a payment before it is made, never about this one: refused, the
// customer's money would be in no book.
func (p invoicePayments) record(ctx context.Context, data map[string]any) (map[string]any, error) {
	return p.s.Payments().Create(crud.WithOwnRecordEvent(afterProvider(ctx)), data)
}

func (p invoicePayments) invoice(ctx context.Context, id string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	invoice, err := p.s.lockInvoiceRow(ctx, scope.TenantID, scope.CompanyID, id)
	if err != nil {
		return nil, err
	}
	if invoice == nil {
		return nil, apperr.Conflict("the invoice is no longer there")
	}
	return invoice, nil
}

func invoiceName(invoice map[string]any) string {
	if number := strings.TrimSpace(conv.AsString(invoice["invoice_number"])); number != "" {
		return "invoice " + number
	}
	return "the invoice"
}

func (p invoicePayments) Settle(ctx context.Context, a onlinepay.Attempt) (onlinepay.Outcome, error) {
	invoice, err := p.invoice(ctx, a.ReferenceID)
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	due, err := invoiceSettlementAmount(invoice, "balance_due")
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	data := p.receipt(a, invoice)
	data["reference_type"], data["reference_id"] = "invoice", a.ReferenceID
	payment, err := p.record(ctx, data)
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	out := onlinepay.Outcome{PaymentID: crud.Stringify(payment["id"]), Applied: true}
	if amount := a.Amount.InexactFloat64(); exceedsAlloc(amount, due, invoice) {
		out.Review = onlinepay.ReviewOverpaid
		out.Note = fmt.Sprintf("The customer paid %s %s online, and only %s was still due on %s. "+
			"The rest went to the customer's other open invoices, or is a credit on their account. Check it, or refund the difference.",
			a.Currency, a.Amount.String(), formatAllocAmount(due, invoice), invoiceName(invoice))
	}
	return out, nil
}

func formatAllocAmount(v float64, row map[string]any) string {
	return fmt.Sprintf("%.*f", allocDecimals(row), v)
}

func (p invoicePayments) Hold(ctx context.Context, a onlinepay.Attempt, why error) (onlinepay.Outcome, error) {
	invoice, err := p.invoice(ctx, a.ReferenceID)
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	payment, err := p.record(ctx, p.receipt(a, invoice))
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	note := fmt.Sprintf("The customer paid %s %s online for %s, which could not take it", a.Currency, a.Amount.String(), invoiceName(invoice))
	if why != nil {
		note += ": " + apperr.ClientMessage(why)
	}
	return onlinepay.Outcome{
		PaymentID: crud.Stringify(payment["id"]),
		Review:    onlinepay.ReviewHeld,
		Note: note + ". The money was recorded on the customer's account, where it pays their other open invoices or stays as a credit. " +
			"Check it, or refund the customer.",
	}, nil
}

func (p invoicePayments) Tell(ctx context.Context, a onlinepay.Attempt) error {
	notes := crud.Get("Notification")
	if notes == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	invoice, err := p.s.Repo().Get(ctx, "Invoice", a.ReferenceID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	holders, err := plugincaps.PermissionHolders(ctx, p.s.authz, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: "payment", Action: plugincaps.ActionCreate,
	})
	if err != nil {
		return fmt.Errorf("list who records payments: %w", err)
	}
	title := "An online payment needs your attention"
	if a.ReviewReason == onlinepay.ReviewRefunded {
		title = "An online payment was refunded"
	}
	told := 0
	for _, h := range holders {
		if told == maxOnlinePaymentNotices {
			break
		}
		if invoice != nil && !p.s.authz.PassesDataScope(h.Ctx, "Invoice", invoice) {
			continue
		}
		// The notice is the company's, written by nobody who is signed in.
		if _, err := notes.Create(tenant.WithScope(ctx, tenant.Scope{TenantID: scope.TenantID, CompanyID: scope.CompanyID}), map[string]any{
			"auth_user_id": h.UserID, "type": OnlinePaymentNotification, "priority": "high",
			"title": title, "message": a.ReviewNote,
			"entity_type": "Invoice", "entity_id": a.ReferenceID,
			"action_url": "/sales/invoice?id=" + a.ReferenceID,
		}); err != nil {
			return err
		}
		told++
	}
	return nil
}

type listOnlinePaymentsRequest struct {
	// InvoiceID keeps the payments of one invoice.
	InvoiceID string `json:"invoice_id"`
	// NeedsReview keeps the ones nobody has dealt with yet.
	NeedsReview bool `json:"needs_review"`
}

type listOnlinePaymentsResponse struct {
	Payments []onlinepay.Attempt `json:"payments"`
	// UnfinishedRefund is a card refund of the invoice that still has to be
	// sent, or is not in the books yet.
	UnfinishedRefund *unfinishedCardRefund `json:"unfinished_refund,omitempty"`
}

type reviewOnlinePaymentRequest struct {
	ID string `json:"id"`
}

type reviewOnlinePaymentResponse struct {
	Payment *onlinepay.Attempt `json:"payment"`
}

// RegisterOnlinePaymentFunctions registers what the company's staff see of
// the payments customers made online.
func RegisterOnlinePaymentFunctions(registry *functions.Registry, pay *onlinepay.Service, svc Service) {
	functions.RegisterTyped(registry, "getOnlinePaymentAttempts",
		func(ctx context.Context, req listOnlinePaymentsRequest) (listOnlinePaymentsResponse, error) {
			f := onlinepay.AttemptFilter{NeedsReview: req.NeedsReview}
			if id := strings.TrimSpace(req.InvoiceID); id != "" {
				f.Purpose, f.ReferenceID = onlinepay.PurposeInvoice, id
			}
			payments, err := pay.Attempts(ctx, f)
			out := listOnlinePaymentsResponse{Payments: payments}
			if s, ok := svc.(*DefaultService); ok && err == nil && f.ReferenceID != "" && len(payments) > 0 {
				out.UnfinishedRefund, err = s.unfinishedCardRefund(ctx, f.ReferenceID)
			}
			return out, err
		}, functions.WithPermission("payment", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())

	functions.RegisterTyped(registry, "markOnlinePaymentReviewed",
		func(ctx context.Context, req reviewOnlinePaymentRequest) (reviewOnlinePaymentResponse, error) {
			payment, err := pay.MarkReviewed(ctx, req.ID)
			return reviewOnlinePaymentResponse{Payment: payment}, err
		}, functions.WithPermission("payment", plugincaps.ActionEdit), functions.WithWholeCompany(), functions.WithoutRecord())
}
