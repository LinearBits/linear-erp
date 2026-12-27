package service

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type refundInvoiceCardRequest struct {
	InvoiceID string  `json:"invoice_id"`
	Amount    float64 `json:"amount"`
	Reason    string  `json:"reason"`
	// IdempotencyKey names the refund: the same key never gives money back twice.
	IdempotencyKey string `json:"idempotency_key"`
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
		}, functions.WithPermission("payment", plugincaps.ActionEdit), functions.WithWholeCompany(), functions.WithoutRecord())
}
