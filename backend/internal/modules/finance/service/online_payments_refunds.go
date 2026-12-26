package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type refundInvoiceCardRequest struct {
	InvoiceID string  `json:"invoice_id"`
	Amount    float64 `json:"amount"`
	Reason    string  `json:"reason"`
}

type refundInvoiceCardResponse struct {
	PaymentID        string  `json:"payment_id"`
	ProviderRefundID string  `json:"provider_refund_id"`
	Amount           float64 `json:"amount"`
	Currency         string  `json:"currency"`
}

type listRefundJobsRequest struct {
	Status string `json:"status"`
}

type listRefundJobsResponse struct {
	Jobs []onlinepay.RefundJob `json:"jobs"`
}

type retryRefundJobRequest struct {
	ID string `json:"id"`
}

type retryRefundJobResponse struct {
	Job *onlinepay.RefundJob `json:"job"`
}

// RegisterOnlineRefundFunctions registers ERP-initiated card refunds for
// online-paid invoices and visibility/retry controls for queued card refunds.
func RegisterOnlineRefundFunctions(registry *functions.Registry, pay *onlinepay.Service, svc Service) {
	functions.RegisterTyped(registry, "refundOnlineInvoicePayment",
		func(ctx context.Context, req refundInvoiceCardRequest) (*refundInvoiceCardResponse, error) {
			s, ok := svc.(*DefaultService)
			if !ok || pay == nil {
				return nil, apperr.ServiceUnavailable("Online payments are not set up on this server.")
			}
			return s.refundOnlineInvoiceCard(ctx, pay, req)
		}, functions.WithPermission("payment", plugincaps.ActionEdit), functions.WithWholeCompany())

	functions.RegisterTyped(registry, "getOnlineRefundJobs",
		func(ctx context.Context, req listRefundJobsRequest) (listRefundJobsResponse, error) {
			if pay == nil {
				return listRefundJobsResponse{}, apperr.ServiceUnavailable("Online payments are not set up on this server.")
			}
			jobs, err := pay.ListRefundJobs(ctx, req.Status)
			return listRefundJobsResponse{Jobs: jobs}, err
		}, functions.WithPermission("payment", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())

	functions.RegisterTyped(registry, "retryOnlineRefundJob",
		func(ctx context.Context, req retryRefundJobRequest) (retryRefundJobResponse, error) {
			if pay == nil {
				return retryRefundJobResponse{}, apperr.ServiceUnavailable("Online payments are not set up on this server.")
			}
			job, err := pay.RetryRefundJob(ctx, req.ID)
			return retryRefundJobResponse{Job: job}, err
		}, functions.WithPermission("payment", plugincaps.ActionEdit), functions.WithWholeCompany())
}

func (s *DefaultService) refundOnlineInvoiceCard(ctx context.Context, pay *onlinepay.Service, req refundInvoiceCardRequest) (*refundInvoiceCardResponse, error) {
	invoiceID := strings.TrimSpace(req.InvoiceID)
	reason := strings.TrimSpace(req.Reason)
	if invoiceID == "" {
		return nil, apperr.Validation("invoice_id is required")
	}
	if req.Amount <= 0 {
		return nil, apperr.Validation("amount must be more than zero")
	}
	if reason == "" {
		return nil, apperr.Validation("reason is required")
	}
	if len([]rune(reason)) > 200 {
		return nil, apperr.Validation("reason must be 200 characters or fewer")
	}
	if db.TxFromContext(ctx) != nil {
		return nil, apperr.Internal("card refunds cannot run inside a database transaction", nil)
	}
	invoice, err := s.Repo().Get(ctx, "Invoice", invoiceID)
	if err != nil {
		return nil, err
	}
	if invoice == nil {
		return nil, apperr.NotFound("Invoice", invoiceID)
	}
	if !s.authz.PassesDataScope(ctx, "Invoice", invoice) {
		return nil, apperr.NotFound("Invoice", invoiceID)
	}
	attempts, err := pay.Attempts(ctx, onlinepay.AttemptFilter{
		Purpose: onlinepay.PurposeInvoice, ReferenceID: invoiceID,
	})
	if err != nil {
		return nil, err
	}
	currency := strings.ToUpper(strings.TrimSpace(conv.AsString(invoice["currency"])))
	var refundable decimal.Decimal
	var refundedBefore decimal.Decimal
	for _, a := range attempts {
		if a.Status != onlinepay.StatusPaid && a.Status != onlinepay.StatusNeedsReview && a.Status != onlinepay.StatusRefunded {
			continue
		}
		if currency == "" {
			currency = a.Currency
		}
		refundedBefore = refundedBefore.Add(a.Refunded)
		rem := a.Amount.Sub(a.Refunded)
		if rem.IsPositive() {
			refundable = refundable.Add(rem)
		}
	}
	if !refundable.IsPositive() {
		return nil, apperr.Conflict("No refundable online payment was found on this invoice.")
	}
	decimals := money.Decimals(currency)
	want := decimal.NewFromFloat(req.Amount).Round(int32(decimals))
	if !want.IsPositive() {
		return nil, apperr.Validation("amount must be more than zero")
	}
	if want.GreaterThan(refundable) {
		return nil, apperr.Validation(fmt.Sprintf("Only %s %s is left to refund on this invoice's online payments.", currency, refundable.StringFixed(int32(decimals))))
	}
	key := fmt.Sprintf("invoice:%s:%d:%d", invoiceID,
		money.ToMinor(refundedBefore.InexactFloat64(), decimals),
		money.ToMinor(want.InexactFloat64(), decimals))

	// Run provider HTTP refund outside any database transaction.
	back, err := pay.Refund(ctx, onlinepay.RefundOrder{
		Purpose: onlinepay.PurposeInvoice, ReferenceID: invoiceID, Key: key, Amount: want,
	})
	if err != nil {
		msg := err.Error()
		var rp *onlinepay.RefundProblem
		if errors.As(err, &rp) {
			msg = rp.Staff
		}
		return nil, apperr.Conflict("The card refund could not be completed: " + msg)
	}

	var paymentID string
	scope := tenant.FromContext(ctx)
	txErr := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		created, cErr := s.Payments().Create(txCtx, map[string]any{
			"tenant_id":        scope.TenantID,
			"company_id":       scope.CompanyID,
			"payment_type":     types.PaymentTypeCustomerRefund,
			"direction":        paymentflow.Out,
			"customer_id":      crud.Stringify(invoice["customer_id"]),
			"amount":           want.InexactFloat64(),
			"currency":         back.Currency,
			"status":           "completed",
			"payment_method":   "card",
			"paid_at":          time.Now().UTC(),
			"reference_type":   "invoice",
			"reference_id":     invoiceID,
			"reference_number": back.ProviderRefundID,
			"void_reason":      reason,
			"raw_payload": map[string]any{
				"source": "online_refund", "invoice_id": invoiceID, "provider_refund_id": back.ProviderRefundID, "reason": reason,
			},
			paymentKeyField: "online-refund:" + key,
		})
		if cErr != nil {
			return cErr
		}
		paymentID = crud.Stringify(created["id"])
		return nil
	})
	if txErr != nil {
		return nil, apperr.Conflict("The money went back to the customer's card (" + back.ProviderRefundID + "), but recording the refund payment failed: " + apperr.ClientMessage(txErr))
	}
	return &refundInvoiceCardResponse{
		PaymentID:        paymentID,
		ProviderRefundID: back.ProviderRefundID,
		Amount:           want.InexactFloat64(),
		Currency:         back.Currency,
	}, nil
}
