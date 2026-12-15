package service

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (s *DefaultService) validatePOSCheckoutLogic(ctx context.Context, p saleParams) error {
	result := evaluatePOSCheckoutValidate(ctx, p)
	if result.Valid {
		return nil
	}
	msg := result.RejectionReason
	if msg == "" {
		msg = "Checkout validation failed"
	}
	return apperr.Validation(msg)
}
