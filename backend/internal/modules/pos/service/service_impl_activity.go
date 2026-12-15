package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) RecordPosProductClick(
	ctx context.Context,
	req types.RecordPosProductClickRequest,
) (*types.RecordActivityResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RecordPosProductClick")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}

	if err := s.posRepo.RecordPosProductClick(ctx, resolved.TenantID, resolved.CompanyID, resolved.UserID, req.ProductID); err != nil {
		logging.LogErrorEvent(ctx, "pos.activity.record_click_failed", err)
		return nil, err
	}

	return &types.RecordActivityResponse{Success: true}, nil
}
