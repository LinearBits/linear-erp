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

const maxApproverCandidates = 1000

// CountCompanyApprovers implements plugincaps.CompanyApproverCounter: the
// distinct users other than req.UserID with an active role row for the tenant
// (tenant-wide or for req.CompanyID) whose account is not deactivated and
// whose own role grants req.Resource/req.Action with CanApproveOrders, up to
// limit.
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
	seen := map[string]bool{strings.TrimSpace(req.UserID): true}
	count := 0
	for _, row := range rows {
		uid := strings.TrimSpace(conv.AsString(row["auth_user_id"]))
		rowCompany := strings.TrimSpace(conv.AsString(row["company_id"]))
		if uid == "" || seen[uid] || (rowCompany != "" && rowCompany != companyID) {
			continue
		}
		seen[uid] = true
		users, err := p.repo.ListData(lookupCtx, "User", map[string]any{"id": uid}, 1, 0)
		if err != nil {
			return 0, err
		}
		if len(users) == 0 || !usableApprover(users[0]) {
			continue
		}
		limits, err := p.RoleLimitsForUser(ctx, plugincaps.AuthorizeRequest{
			UserID: uid, TenantID: tenantID, CompanyID: companyID, Resource: req.Resource, Action: req.Action,
		})
		if err != nil {
			if apperr.IsForbidden(err) {
				continue
			}
			return 0, err
		}
		if limits.CanApproveOrders {
			count++
			if count >= limit {
				break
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
