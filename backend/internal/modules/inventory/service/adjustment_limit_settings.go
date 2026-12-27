package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// withCompanyAdjustmentLimit applies the company's adjustment approval limit
// (inventory setting adjustment_approval_qty) to a role that has one: a stock
// clerk's adjustment above it waits for approval. A role without a limit
// (managers, owners) keeps none, and a company that never saved the setting
// keeps the role's built-in limit.
func (s *DefaultService) withCompanyAdjustmentLimit(ctx context.Context, resolved tenant.ResolvedScope, limits plugincaps.RoleLimits) (plugincaps.RoleLimits, error) {
	if limits.MaxStockAdjustment <= 0 {
		return limits, nil
	}
	settings, err := inventorysettings.ReadInventory(ctx, s.deps.CRUD, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return limits, err
	}
	if settings.AdjustmentApprovalQty > 0 {
		limits.MaxStockAdjustment = settings.AdjustmentApprovalQty
	}
	return limits, nil
}
