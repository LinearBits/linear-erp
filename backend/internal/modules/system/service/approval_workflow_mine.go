package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// myApprovalRequestsLimit bounds one read of the caller's own requests; the
// newest are returned.
const myApprovalRequestsLimit = 200

// myApprovalRequests is getMyApprovalRequests' payload.
type myApprovalRequests struct {
	// RecordType narrows to one approval record type (payroll_run, …).
	RecordType string `json:"record_type"`
	// Status narrows to one status; empty means pending.
	Status string `json:"status"`
}

// registerMyApprovalRequests registers getMyApprovalRequests: the approval
// requests the caller submitted in the active company. Whoever sends a record
// for approval must be able to see that it is still waiting, and what became
// of it, without the right to read every request of the company
// (approvalworkflow:view): a payroll officer's run otherwise offers "Request
// approval" again after a reload. Only the caller's own requests are
// returned, and only what names the record and its state: never who approves
// or the decision history.
func registerMyApprovalRequests(registry *functions.Registry, requests func() crud.Service, poolFn func() db.Pool) {
	functions.RegisterTyped(registry, "getMyApprovalRequests",
		func(ctx context.Context, req myApprovalRequests) (map[string]any, error) {
			scope := tenant.FromContext(ctx)
			userID := strings.TrimSpace(scope.UserID)
			if userID == "" || strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
				return nil, apperr.Unauthorized("sign in to a company to see your approval requests")
			}
			status := strings.ToLower(strings.TrimSpace(req.Status))
			if status == "" {
				status = approvalchain.StatusPending
			}
			recordType := strings.TrimSpace(req.RecordType)
			if poolFn != nil {
				if pool := poolFn(); pool != nil {
					items, err := listMyApprovalRequestsSQL(ctx, pool, scope.TenantID, scope.CompanyID, status, recordType, userID)
					if err != nil {
						return nil, err
					}
					return map[string]any{"items": items}, nil
				}
			}
			svc := requests()
			if svc == nil {
				return nil, apperr.ServiceUnavailable("approval requests are not available")
			}
			filters := map[string]any{
				"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
				"status": status, "__skip_total": true,
			}
			if recordType != "" {
				filters["entity_type"] = recordType
			}
			items, err := listMyApprovalRequests(ctx, svc, filters, userID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items}, nil
		},
		functions.WithAllowAll(), functions.WithReadOnly(),
	)
}

func listMyApprovalRequestsSQL(ctx context.Context, pool db.Pool, tenantID, companyID, status, recordType, userID string) ([]map[string]any, error) {
	rows, err := db.Querier(ctx, pool).Query(ctx, `
		SELECT id, entity_type, entity_id, status, created_at, updated_at
		FROM approval_workflows
		WHERE tenant_id = $1::uuid
		  AND company_id = $2
		  AND status = $3
		  AND deleted_at IS NULL
		  AND ($4 = '' OR entity_type = $4)
		  AND (
		    created_by_id = $5
		    OR (jsonb_typeof(chain->'requester_ids') = 'array' AND (chain->'requester_ids') @> jsonb_build_array($5::text))
		    OR (jsonb_typeof(raw_payload->'requester_ids') = 'array' AND (raw_payload->'requester_ids') @> jsonb_build_array($5::text))
		  )
		ORDER BY created_at DESC, id DESC
		LIMIT $6`,
		tenantID, companyID, status, recordType, userID, myApprovalRequestsLimit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, entityType, entityID, rowStatus string
		var createdAt, updatedAt any
		if err := rows.Scan(&id, &entityType, &entityID, &rowStatus, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{
			"id":          id,
			"entity_type": entityType,
			"entity_id":   entityID,
			"status":      rowStatus,
			"created_at":  createdAt,
			"updated_at":  updatedAt,
		})
	}
	return items, rows.Err()
}

// approvalRequestLister reads one page of approval requests.
type approvalRequestLister interface {
	ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error)
}

// listMyApprovalRequests pages through the company's requests, newest first,
// keeping the ones userID sent, until it has myApprovalRequestsLimit of them.
func listMyApprovalRequests(ctx context.Context, svc approvalRequestLister, filters map[string]any, userID string) ([]map[string]any, error) {
	items := make([]map[string]any, 0)
	for offset := int32(0); ; offset += myApprovalRequestsLimit {
		rows, err := svc.ListData(ctx, filters, myApprovalRequestsLimit, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if !requestedBy(row, userID) {
				continue
			}
			items = append(items, map[string]any{
				"id":          row["id"],
				"entity_type": row["entity_type"],
				"entity_id":   row["entity_id"],
				"status":      row["status"],
				"created_at":  row["created_at"],
				"updated_at":  row["updated_at"],
			})
			if len(items) == myApprovalRequestsLimit {
				return items, nil
			}
		}
		if len(rows) < myApprovalRequestsLimit {
			break
		}
	}
	return items, nil
}

func requestedBy(row map[string]any, userID string) bool {
	if snap := approvalchain.SnapshotOf(row); snap != nil && slices.Contains(snap.RequesterIDs, userID) {
		return true
	}
	return route.IsRequester(row, userID) || conv.AsString(row["created_by_id"]) == userID
}
