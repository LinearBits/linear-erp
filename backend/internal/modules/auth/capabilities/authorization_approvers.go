package capabilities

import (
	"context"
	"slices"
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
	if limit < 1 {
		limit = 1
	}
	members, truncated, err := p.companyMembers(ctx, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	if truncated {
		return limit, nil // too many role rows to inspect: assume other approvers exist
	}
	excludedUserID := strings.TrimSpace(req.UserID)
	members = slices.DeleteFunc(members, func(m plugincaps.PermissionHolder) bool { return m.UserID == excludedUserID })

	canApproveWith := make(map[string]bool)
	var candidateIDs []string
	for _, member := range members {
		userCtx := member.Ctx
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
			candidateIDs = append(candidateIDs, member.UserID)
		}
	}
	if len(candidateIDs) == 0 {
		return 0, nil
	}

	usable, err := p.usableAccounts(ctx, tenantID, candidateIDs)
	if err != nil {
		return 0, err
	}
	return min(len(usable), limit), nil
}

// companyMembers are the users with a role in effect in the company (their
// own company's or tenant-wide), each with a context carrying their roles.
// truncated reports that there were more role rows than it reads.
func (p *authorizationPort) companyMembers(ctx context.Context, tenantID, companyID string) (members []plugincaps.PermissionHolder, truncated bool, err error) {
	rows, err := p.activeUserRolesForCompany(ctx, tenantID, companyID, map[string]any{
		"tenant_id": tenantID,
		"is_active": true,
	}, maxApproverCandidates, 0)
	if err != nil {
		return nil, false, err
	}
	truncated = len(rows) >= maxApproverCandidates
	rows = p.withBaseRoles(ctx, tenantID, rows)
	rolesByUser := make(map[string][]map[string]any)
	var userOrder []string
	for _, row := range rows {
		uid := strings.TrimSpace(conv.AsString(row["auth_user_id"]))
		rowCompany := strings.TrimSpace(conv.AsString(row["company_id"]))
		if uid == "" || (rowCompany != "" && rowCompany != companyID) {
			continue
		}
		if _, exists := rolesByUser[uid]; !exists {
			userOrder = append(userOrder, uid)
		}
		rolesByUser[uid] = append(rolesByUser[uid], row)
	}
	for _, uid := range userOrder {
		if userCtx, ok := p.actingContext(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uid}, rolesByUser[uid]); ok {
			members = append(members, plugincaps.PermissionHolder{UserID: uid, Ctx: userCtx})
		}
	}
	return members, truncated, nil
}

// usableAccounts are those of userIDs whose account may still sign in.
func (p *authorizationPort) usableAccounts(ctx context.Context, tenantID string, userIDs []string) (map[string]bool, error) {
	lookupCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	usable := make(map[string]bool, len(userIDs))
	for chunk := range slices.Chunk(userIDs, approverBatchSize) {
		users, err := p.repo.ListData(lookupCtx, "User", map[string]any{
			"id": map[string]any{"$in": chunk},
		}, int32(len(chunk)), 0)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			if usableApprover(u) {
				usable[strings.TrimSpace(conv.AsString(u["id"]))] = true
			}
		}
	}
	return usable, nil
}

// PermissionHolders implements plugincaps.CompanyPermissionHolders.
func (p *authorizationPort) PermissionHolders(ctx context.Context, req plugincaps.AuthorizeRequest) ([]plugincaps.PermissionHolder, error) {
	tenantID, companyID := strings.TrimSpace(req.TenantID), strings.TrimSpace(req.CompanyID)
	if tenantID == "" || companyID == "" {
		return nil, apperr.Validation("tenant and company are required to list who holds a permission")
	}
	if p.repo == nil {
		return nil, plugincaps.ErrPermissionHoldersUnavailable
	}
	members, _, err := p.companyMembers(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]bool)
	var holders []plugincaps.PermissionHolder
	var ids []string
	for _, m := range members {
		key := tenant.GrantsKey(tenant.FromContext(m.Ctx).Grants())
		may, cached := allowed[key]
		if !cached {
			err := p.CheckPermission(plugincaps.WithSilentPermissionCheck(m.Ctx), req.Resource, req.Action)
			if err != nil && !apperr.IsForbidden(err) {
				return nil, err
			}
			may = err == nil
			allowed[key] = may
		}
		if may {
			holders = append(holders, m)
			ids = append(ids, m.UserID)
		}
	}
	if len(holders) == 0 {
		return nil, nil
	}
	usable, err := p.usableAccounts(ctx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(holders, func(h plugincaps.PermissionHolder) bool { return !usable[h.UserID] }), nil
}

var _ plugincaps.CompanyPermissionHolders = (*authorizationPort)(nil)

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
