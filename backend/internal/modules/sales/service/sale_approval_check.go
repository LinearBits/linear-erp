package service

import (
	"context"
	"errors"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// SaleApprovalCheck is what checkSaleApproval answers: the approval checkout
// would refuse this cart without, in checkout's own words and binding.
type SaleApprovalCheck struct {
	Required bool           `json:"required"`
	Message  string         `json:"message,omitempty"`
	Approval map[string]any `json:"approval,omitempty"`
}

// CheckSaleApproval tells the till, when payment opens, whether the cart's
// discount needs a manager, so the cashier asks before taking the money. It
// prices the cart and judges the discount exactly as checkout does and writes
// nothing. Any other reason checkout would refuse the cart is left to
// checkout, which decides again: an answer here never lets a sale through.
func (s *DefaultService) CheckSaleApproval(ctx context.Context, req types.ProcessSaleRequest) (*SaleApprovalCheck, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CheckSaleApproval")
	defer span.End()

	// A token in the request would be spent; what is asked is what is needed.
	req.DiscountApprovalToken = ""
	p, ctx, err := s.parseSaleParams(ctx, req)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		bound, err := s.bindSaleSession(txCtx, p)
		if err != nil {
			return err
		}
		_, err = s.reconcileSaleTotals(txCtx, s.Repo(), bound)
		return err
	})
	if details, message, ok := approvalRequiredDetails(err); ok {
		return &SaleApprovalCheck{Required: true, Message: message, Approval: details}, nil
	}
	if err != nil && apperr.HTTPStatus(err) >= 500 {
		return nil, err
	}
	return &SaleApprovalCheck{}, nil
}

// approvalRequiredDetails returns the binding a refusal asks an approval for.
func approvalRequiredDetails(err error) (map[string]any, string, bool) {
	var app *apperr.AppError
	if !errors.As(err, &app) {
		return nil, "", false
	}
	details, ok := app.Details.(map[string]any)
	if !ok || details["reason"] != "approval_required" {
		return nil, "", false
	}
	return details, app.Message, true
}
