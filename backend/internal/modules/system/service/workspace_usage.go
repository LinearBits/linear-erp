package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// GetWorkspaceUsage counts the people, companies and tills of the caller's
// workspace next to what its plan covers.
func (s *DefaultService) GetWorkspaceUsage(ctx context.Context, _ struct{}) (*entitlements.WorkspaceUse, error) {
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return nil, err
	}
	tills, err := tillCounter(ctx, s.registry)
	if err != nil {
		return nil, err
	}
	use, err := entitlements.UseOf(ctx, postgres.Querier(ctx, s.dbPool), scope.TenantID, tills)
	if err != nil {
		return nil, apperr.Internal("count what the workspace uses", err)
	}
	return &use, nil
}
