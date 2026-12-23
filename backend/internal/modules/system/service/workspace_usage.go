package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetWorkspaceUsage counts the people, companies and tills of the caller's
// workspace next to what its plan covers.
func (s *DefaultService) GetWorkspaceUsage(ctx context.Context, _ struct{}) (*entitlements.WorkspaceUse, error) {
	tills, err := tillCounter(ctx, s.registry)
	if err != nil {
		return nil, err
	}
	use, err := entitlements.UseOf(ctx, postgres.Querier(ctx, s.dbPool), tenant.FromContext(ctx).TenantID, tills)
	if err != nil {
		return nil, apperr.Internal("count what the workspace uses", err)
	}
	return &use, nil
}
