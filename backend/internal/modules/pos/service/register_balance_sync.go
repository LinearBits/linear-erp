package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
)

// cashMovementRegisterDelta returns signed change to register.current_balance for a movement.
func cashMovementRegisterDelta(movementType string, amount float64) float64 {
	return types.CashMovementSignedAmount(movementType, amount)
}

func (s *DefaultService) syncRegisterBalanceDelta(
	ctx context.Context,
	tenantID, companyID, registerID string,
	delta float64,
) error {
	if registerID == "" || delta == 0 {
		return nil
	}
	return s.posRepo.IncrementRegisterBalance(ctx, tenantID, companyID, registerID, delta)
}
