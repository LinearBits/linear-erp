package service

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

func (s *DefaultService) validatePOSCheckoutLogic(ctx context.Context, p saleParams) error {
	loyaltyRate, err := saleLoyaltyRedemptionRate(ctx, s.Repo(), p)
	if err != nil {
		return err
	}
	result := evaluatePOSCheckoutValidate(ctx, p, checkoutPayments(p, loyaltyRate))
	if result.Valid {
		return nil
	}
	msg := result.RejectionReason
	if msg == "" {
		msg = "Checkout validation failed"
	}
	return logicinvoke.Refused(ctx, posCheckoutValidateLogicKey, apperr.Validation(msg))
}
