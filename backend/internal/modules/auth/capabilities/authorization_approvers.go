package capabilities

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxApproverCandidates = 1000
	approverBatchSize     = 500
)

type approverRoleKey struct {
	role           string
	roleID         string
	baseRoleType   string
	claimCompanyID string
}

type resolvedUserRole struct {
	userID         string
	role           string
	roleID         string
	baseRoleType   string
	roleTenantID   string
	claimCompanyID string
}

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

	now := time.Now().UTC()
	resolvedUsers := make([]resolvedUserRole, 0, len(userOrder))
	missingRoleSet := make(map[string]struct{})
	var missingRoleIDs []string
	for _, uid := range userOrder {
		target := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uid}
		best := selectEffectiveUserRoleForScope(rolesByUser[uid], target, now)
		if best == nil {
			continue
		}
		role := strings.TrimSpace(conv.AsString(best["role_type"]))
		roleID := strings.TrimSpace(conv.AsString(best["role_id"]))
		baseRoleType := strings.TrimSpace(conv.AsString(best["base_role_type"]))
		if baseRoleType == "" && roleID != "" {
			if _, seenRole := missingRoleSet[roleID]; !seenRole {
				missingRoleSet[roleID] = struct{}{}
				missingRoleIDs = append(missingRoleIDs, roleID)
			}
		}
		resolvedUsers = append(resolvedUsers, resolvedUserRole{
			userID:         uid,
			role:           role,
			roleID:         roleID,
			baseRoleType:   baseRoleType,
			roleTenantID:   conv.AsString(best["tenant_id"]),
			claimCompanyID: strings.TrimSpace(conv.AsString(best["company_id"])),
		})
	}
	if len(resolvedUsers) == 0 {
		return 0, nil
	}

	baseRoleByID := make(map[string]string, len(missingRoleIDs))
	for start := 0; start < len(missingRoleIDs); start += approverBatchSize {
		end := min(start+approverBatchSize, len(missingRoleIDs))
		chunk := missingRoleIDs[start:end]
		if roles, rErr := p.repo.ListData(lookupCtx, "Role", map[string]any{
			"id": map[string]any{"$in": chunk},
		}, int32(len(chunk)), 0); rErr == nil {
			for _, r := range roles {
				if rid := strings.TrimSpace(conv.AsString(r["id"])); rid != "" {
					baseRoleByID[rid] = strings.TrimSpace(conv.AsString(r["base_role_type"]))
				}
			}
		}
	}

	roleCanApprove := make(map[approverRoleKey]bool)
	var candidateIDs []string
	for _, ru := range resolvedUsers {
		baseRole := ru.baseRoleType
		if baseRole == "" && ru.roleID != "" {
			baseRole = baseRoleByID[ru.roleID]
		}
		role := ru.role
		if role == "" {
			role = baseRole
		}
		if role == "" {
			continue
		}
		role = tenant.NormalizeRoleForScope(role, ru.roleTenantID)
		key := approverRoleKey{
			role:           role,
			roleID:         ru.roleID,
			baseRoleType:   baseRole,
			claimCompanyID: ru.claimCompanyID,
		}
		canApprove, cached := roleCanApprove[key]
		if !cached {
			target := tenant.Scope{
				TenantID:     tenantID,
				CompanyID:    companyID,
				UserID:       ru.userID,
				Role:         role,
				RoleID:       ru.roleID,
				BaseRoleType: baseRole,
			}
			userClaims := &platformauth.Claims{
				UserID:       ru.userID,
				TenantID:     tenantID,
				CompanyID:    ru.claimCompanyID,
				Role:         role,
				RoleID:       ru.roleID,
				BaseRoleType: baseRole,
			}
			userCtx := context.WithValue(tenant.WithScope(ctx, target), platformauth.ClaimsContextKey, userClaims)
			limits, lErr := p.CheckPermissionWithLimits(userCtx, req.Resource, req.Action)
			if lErr != nil {
				if !apperr.IsForbidden(lErr) {
					return 0, lErr
				}
				canApprove = false
			} else {
				canApprove = limits.CanApproveOrders
			}
			roleCanApprove[key] = canApprove
		}
		if canApprove {
			candidateIDs = append(candidateIDs, ru.userID)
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
