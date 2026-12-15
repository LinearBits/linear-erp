package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func resolveReportScope(ctx context.Context, req types.ReportRequest) (tenant.ResolvedScope, error) {
	return tenant.ResolveScopeWithOptions(ctx, req.TenantID, req.CompanyID, tenant.ResolveScopeOptions{
		AllowBodyTenantWhenContextEmpty: false,
	})
}

// buildScopeFilters returns the tenant/company/soft-delete filters for a
// report and validates the requested date bounds.
func (s *DefaultReportService) buildScopeFilters(
	ctx context.Context,
	req types.ReportRequest,
) (map[string]any, tenant.ResolvedScope, error) {
	resolved, err := resolveReportScope(ctx, req)
	if err != nil {
		return nil, tenant.ResolvedScope{}, logging.LogAndReturn(
			ctx,
			"reports.scope_resolve_failed",
			fmt.Errorf("resolve report scope: %w", err),
		)
	}
	if req.DateFrom != "" {
		if _, _, err := parseReportDate(req.DateFrom); err != nil {
			return nil, tenant.ResolvedScope{}, logging.LogAndReturn(
				ctx,
				"reports.scope_invalid_date_from",
				apperr.Validation("date_from must be a valid date or RFC3339 timestamp"),
			)
		}
	}
	if req.DateTo != "" {
		if _, _, err := parseReportDate(req.DateTo); err != nil {
			return nil, tenant.ResolvedScope{}, logging.LogAndReturn(
				ctx,
				"reports.scope_invalid_date_to",
				apperr.Validation("date_to must be a valid date or RFC3339 timestamp"),
			)
		}
	}

	if req.DateFrom != "" && req.DateTo != "" {
		loc := s.companyLocation(ctx, resolved.CompanyID)
		from, _ := dayStart(req.DateFrom, loc)
		to, _ := dayEnd(req.DateTo, loc)
		if to.Before(from) {
			return nil, tenant.ResolvedScope{}, apperr.Validation("date_to must be on or after date_from")
		}
	}

	filters := map[string]any{
		"tenant_id":  resolved.TenantID,
		"deleted_at": nil,
	}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}
	return filters, resolved, nil
}

// reportMaxRows caps how many rows one report scans; a larger result is
// returned marked incomplete.
var reportMaxRows int64 = 20_000
