package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type pendingTimesheetApprovals struct {
	IDs []string `json:"ids"`
}

func (s *Service) GetPendingTimesheetApprovalIDs(ctx context.Context, _ struct{}) (pendingTimesheetApprovals, error) {
	result := pendingTimesheetApprovals{IDs: []string{}}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" || scope.UserID == "" {
		return result, apperr.Unauthorized("sign in to a company to see timesheet approval status")
	}
	if s.deps.CRUD == nil {
		return result, apperr.ServiceUnavailable("timesheet approval status is not available")
	}
	const batchSize int32 = 100
	approvals := map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"entity_type": approvalchain.RecordTimesheet, "status": approvalchain.StatusPending,
		"__fields": []string{"id", "entity_id"}, "__skip_total": true,
	}
	var cursor string
	for {
		rows, err := s.deps.CRUD.ListData(ctx, approvalchain.RequestEntity, approvals, batchSize, 0)
		if err != nil {
			return result, err
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			if id := conv.AsString(row["entity_id"]); id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			filters := authcore.ApplyDataScopeToFilters(ctx, "Timesheet", map[string]any{
				"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
				"id": map[string]any{"$in": ids}, "status": "submitted",
				"__fields": []string{"id"}, "__skip_total": true,
			})
			visible, err := s.deps.CRUD.ListData(ctx, "Timesheet", filters, batchSize, 0)
			if err != nil {
				return result, err
			}
			for _, row := range visible {
				result.IDs = append(result.IDs, conv.AsString(row["id"]))
			}
		}
		if len(rows) < int(batchSize) {
			return result, nil
		}
		lastID := conv.AsString(rows[len(rows)-1]["id"])
		if lastID == "" || lastID == cursor {
			return result, apperr.ServiceUnavailable("timesheet approval status could not be read completely")
		}
		cursor = lastID
		approvals["id"] = map[string]any{"$gt": cursor}
	}
}
