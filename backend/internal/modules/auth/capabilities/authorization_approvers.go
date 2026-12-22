package capabilities

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxApproverCandidates = 1000
	approverBatchSize     = 500
)

// CountCompanyApprovers implements plugincaps.CompanyApproverCounter: the
// distinct users other than req.UserID with an active role row for the tenant
// (tenant-wide or for req.CompanyID) whose account is not deactivated and
// one of whose roles grants req.Resource/req.Action with CanApproveOrders, up
// to limit.
func (p *authorizationPort) CountCompanyApprovers(ctx context.Context, req plugincaps.AuthorizeRequest, limit int) (int, error) {
	tenantID := strings.TrimSpace(req.TenantID)
	companyID := strings.TrimSpace(req.CompanyID)
	if tenantID == "" || companyID == "" {
		return 0, apperr.Validation("tenant and company are required to count approvers")
	}
	if p.repo == nil {
		return 0, plugincaps.ErrApproverCountUnavailable
	}
	lookupCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	rows, err := p.activeUserRolesForCompany(ctx, tenantID, companyID, map[string]any{
		"tenant_id": tenantID,
		"is_active": true,
	}, maxApproverCandidates, 0)
	if err != nil {
		return 0, err
	}
	if limit < 1 {
		limit = 1
	}
	if len(rows) >= maxApproverCandidates {
		return limit, nil // too many role rows to inspect: assume other approvers exist
	}

	rows = p.withBaseRoles(ctx, tenantID, rows)

	excludedUserID := strings.TrimSpace(req.UserID)
	rolesByUser := make(map[string][]map[string]any)
	var userOrder []string
	for _, row := range rows {
		uid := strings.TrimSpace(conv.AsString(row["auth_user_id"]))
		rowCompany := strings.TrimSpace(conv.AsString(row["company_id"]))
		if uid == "" || uid == excludedUserID || (rowCompany != "" && rowCompany != companyID) {
			continue
		}
		if _, exists := rolesByUser[uid]; !exists {
			userOrder = append(userOrder, uid)
		}
		rolesByUser[uid] = append(rolesByUser[uid], row)
	}
	if len(userOrder) == 0 {
		return 0, nil
	}

	canApproveWith := make(map[string]bool)
	var candidateIDs []string
	for _, uid := range userOrder {
		userCtx, ok := p.actingContext(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uid}, rolesByUser[uid])
		if !ok {
			continue
		}
		key := tenant.GrantsKey(tenant.FromContext(userCtx).Grants())
		canApprove, cached := canApproveWith[key]
		if !cached {
			limits, lErr := p.CheckPermissionWithLimits(userCtx, req.Resource, req.Action)
			if lErr != nil && !apperr.IsForbidden(lErr) {
				return 0, lErr
			}
			canApprove = lErr == nil && limits.CanApproveOrders
			canApproveWith[key] = canApprove
		}
		if canApprove {
			candidateIDs = append(candidateIDs, uid)
		}
	}
	if len(candidateIDs) == 0 {
		return 0, nil
	}

	count := 0
	for start := 0; start < len(candidateIDs); start += approverBatchSize {
		end := min(start+approverBatchSize, len(candidateIDs))
		chunk := candidateIDs[start:end]
		users, uErr := p.repo.ListData(lookupCtx, "User", map[string]any{
			"id": map[string]any{"$in": chunk},
		}, int32(len(chunk)), 0)
		if uErr != nil {
			return 0, uErr
		}
		usableByID := make(map[string]bool, len(users))
		for _, u := range users {
			if usableApprover(u) {
				usableByID[strings.TrimSpace(conv.AsString(u["id"]))] = true
			}
		}
		for _, uid := range chunk {
			if usableByID[uid] {
				count++
				if count >= limit {
					return count, nil
				}
			}
		}
	}
	return count, nil
}

var _ plugincaps.CompanyApproverCounter = (*authorizationPort)(nil)

// usableApprover applies the sign-in rule (identity.AccountUsable) to an
// approver's account row: a switched-off or shut account approves nothing.
func usableApprover(user map[string]any) bool {
	var isActive *bool
	if v, ok := user["is_active"]; ok && v != nil {
		on := conv.ToBool(v)
		isActive = &on
	}
	return identity.AccountUsable(isActive, conv.AsString(user["status"]))
}
