package rbac

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy/rowpolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetUserRoles returns all roles assigned to a user, scoped to the caller's tenant.
func (s *Service) GetUserRoles(
	ctx context.Context,
	req authtypes.GetUserRolesRequest,
) ([]authtypes.UserRoleRecord, error) {
	ctx = logging.WithOperation(ctx, "auth", "GetUserRoles")
	resolved, err := platformauth.VerifyAccess(ctx, "employee", platformauth.ActionView, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}

	callerRole := strings.ToLower(strings.TrimSpace(resolved.Role))
	if !tenant.IsPlatformAdminRole(callerRole) {
		if _, ok := getUserRolesAllowedTypes[callerRole]; !ok {
			return nil, apperr.Forbidden("insufficient permissions to list user roles")
		}
	}

	userID := req.UserID
	if userID == "" {
		userID = req.UserIDAlt
	}
	if strings.TrimSpace(userID) == "" {
		return nil, apperr.Validation("user_id is required")
	}

	filters := map[string]any{"auth_user_id": userID}
	if resolved.TenantID != "" {
		filters["tenant_id"] = resolved.TenantID
	}

	repo := s.crud
	res := pagination.Resolve(1, 100)
	roles, _, err := repo.List(ctx, "UserRole", filters, res.Size, res.Offset)
	if err != nil {
		return nil, apperr.Internal("get user roles", err)
	}
	result := make([]authtypes.UserRoleRecord, 0, len(roles))
	for _, role := range roles {
		roleTenantID := strings.TrimSpace(conv.AsString(role["tenant_id"]))
		roleCompanyID := strings.TrimSpace(conv.AsString(role["company_id"]))
		if resolved.TenantID != "" && roleTenantID != resolved.TenantID {
			continue
		}
		if !tenant.IsTenantAdminRole(callerRole) && callerRole != "setup_admin" &&
			roleCompanyID != "" && roleCompanyID != resolved.CompanyID {
			continue
		}
		result = append(result, authtypes.UserRoleRecord{
			ID:        conv.AsString(role["id"]),
			UserID:    conv.AsString(role["auth_user_id"]),
			RoleType:  conv.AsString(role["role_type"]),
			TenantID:  roleTenantID,
			CompanyID: roleCompanyID,
			IsActive:  conv.ToBool(role["is_active"]),
			IsDefault: conv.ToBool(role["is_default"]),
		})
	}

	return result, nil
}

// AssignUserRole assigns a role to a user within the caller's scope.
func (s *Service) AssignUserRole(
	ctx context.Context,
	req authtypes.AssignUserRoleRequest,
) (authtypes.AuthActionResponse, error) {
	ctx = logging.WithOperation(ctx, "auth", "AssignUserRole")
	mutation, err := s.commitUserRoleAssignment(ctx, req)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	return authtypes.AuthActionResponse{Success: true, Data: assignmentResponse(mutation.assignment)}, nil
}

func (s *Service) validateAssignableRoleID(ctx context.Context, roleID, roleType, tenantID, companyID string) error {
	if roleID == "" {
		return nil
	}
	role, err := s.crud.Get(ctx, "Role", roleID)
	if err != nil || role == nil {
		return apperr.NotFound("role", roleID)
	}
	if active, exists := role["is_active"]; exists && !conv.ToBool(active) {
		return apperr.NotFound("role", roleID)
	}
	if conv.ToBool(role["archived"]) {
		return apperr.NotFound("role", roleID)
	}
	if deletedAt, exists := role["deleted_at"]; exists && deletedAt != nil && strings.TrimSpace(conv.AsString(deletedAt)) != "" {
		return apperr.NotFound("role", roleID)
	}

	roleTenantID := strings.TrimSpace(conv.AsString(role["tenant_id"]))
	isGlobalSystemRole := roleTenantID == "" && conv.ToBool(role["is_system_role"])
	if roleTenantID != tenantID && !isGlobalSystemRole {
		return apperr.NotFound("role", roleID)
	}
	roleCompanyID := strings.TrimSpace(conv.AsString(role["company_id"]))
	if roleCompanyID != "" && roleCompanyID != companyID {
		return apperr.NotFound("role", roleID)
	}

	baseRoleType := strings.TrimSpace(conv.AsString(role["base_role_type"]))
	if baseRoleType == "" {
		baseRoleType = strings.TrimSpace(conv.AsString(role["role_code"]))
	}
	if baseRoleType == "" || normalizeRoleType(baseRoleType) != roleType {
		return apperr.Validation("role_id does not match role_type")
	}
	return s.validateAssignerHoldsRoleGrants(ctx, role)
}

// CheckRoleSwitchRateLimit uses a sliding-window rate limiter.
func (s *Service) CheckRoleSwitchRateLimit(
	ctx context.Context,
	req authtypes.CheckRoleSwitchRateLimitRequest,
) (authtypes.AuthActionResponse, error) {
	key := fmt.Sprintf("auth:role_switch:%s", req.UserID)
	allowed, err := s.rateLimiter.Allow(ctx, key, rateLimitThreshold, rateLimitWindow)
	if err != nil {
		return authtypes.AuthActionResponse{}, apperr.Internal("role switch rate limit", err)
	}
	if !allowed {
		return authtypes.AuthActionResponse{}, apperr.RateLimited(
			fmt.Sprintf("Too many role switches. Limit is %d per %v", rateLimitThreshold, rateLimitWindow),
		)
	}
	return authtypes.AuthActionResponse{Success: true, Data: map[string]any{"allowed": true}}, nil
}

// FindActiveUserRole returns the user's role row of roleType that is in
// effect now, or nil when there is none. user_roles keys the account by
// auth_user_id. A non-empty companyID limits the match to that company's
// assignment or a tenant-wide one (no company).
func (s *Service) FindActiveUserRole(ctx context.Context, userID, tenantID, companyID, roleType string) (map[string]any, error) {
	filters := map[string]any{"auth_user_id": userID, "role_type": roleType}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	res := pagination.Resolve(1, 100)
	rows, _, err := s.crud.List(ctx, "UserRole", filters, res.Size, res.Offset)
	if err != nil {
		return nil, apperr.Internal("list user roles", err)
	}
	now := time.Now().UTC()
	companyID = strings.TrimSpace(companyID)
	for _, row := range rows {
		if !authrepo.UserRoleEffectiveAt(row, now) {
			continue
		}
		if rowCompany := strings.TrimSpace(conv.AsString(row["company_id"])); companyID != "" && rowCompany != "" && rowCompany != companyID {
			continue
		}
		return row, nil
	}
	return nil, nil
}

// EnsureUserRole creates or updates a user_roles row for the given user.
func (s *Service) EnsureUserRole(ctx context.Context, userID, roleType, tenantID, companyID string) error {
	return s.ensureUserRole(ctx, userID, roleType, "", tenantID, companyID, false)
}

func (s *Service) ensureUserRole(
	ctx context.Context,
	userID, roleType, roleID, tenantID, companyID string,
	setRoleID bool,
) error {
	roleType = strings.ToLower(strings.TrimSpace(roleType))
	if roleType == "" {
		return nil
	}
	if tenantWideAssignmentRole(roleType) || strings.EqualFold(roleType, "setup_admin") || tenant.IsPlatformAdminRole(roleType) || strings.EqualFold(roleType, "customer") {
		companyID = ""
	} else if strings.TrimSpace(companyID) == "" {
		return apperr.Validation("company role must be company scoped")
	}

	// A company-scoped caller grants roles in its own company only.
	if scope := tenant.FromContext(ctx); companyID != "" && strings.TrimSpace(scope.CompanyID) != "" &&
		strings.TrimSpace(scope.CompanyID) != strings.TrimSpace(companyID) &&
		!canChangeAssignmentDefaults(tenant.ResolvedScope{Scope: scope}) {
		return apperr.Forbidden("cannot assign a role outside the caller's company")
	}

	repo := s.crud
	res := pagination.Resolve(1, 100)
	existing, _, err := repo.List(ctx, "UserRole", map[string]any{"auth_user_id": userID}, res.Size, res.Offset)
	if err != nil {
		return err
	}
	mutationCtx := rowpolicy.WithGovernedMutation(ctx, "UserRole")

	// reassign moves the user's assignment for this tenant and company to
	// roleType; it reports false when the user has none there.
	reassign := func(rows []map[string]any) (bool, error) {
		r := assignmentToReuse(rows, tenantID, companyID)
		if r == nil {
			return false, nil
		}
		rid := conv.AsString(r["id"])
		prevRole := conv.AsString(r["role_type"])
		sameRole := strings.EqualFold(strings.TrimSpace(prevRole), roleType)
		if sameRole && (!setRoleID || conv.AsString(r["role_id"]) == roleID) && userRoleAssignmentActive(r) {
			return true, nil
		}
		if !callerCanMutateExistingRole(ctx, prevRole) {
			return true, authtypes.ErrCannotAssignRole
		}
		updates := map[string]any{
			"role_type": roleType, "base_role_type": roleType,
			"is_active": true, "status": "active", "valid_from": nil, "expires_at": nil,
		}
		if setRoleID {
			updates["role_id"] = nullableRoleID(roleID)
		} else if !sameRole {
			updates["role_id"] = nil
		}
		if _, err := repo.Update(mutationCtx, "UserRole", rid, updates); err != nil {
			return true, err
		}
		if !sameRole {
			if err := s.replaceTillRole(ctx, userID, tenantID, companyID, strings.TrimSpace(prevRole), roleType); err != nil {
				return true, err
			}
		}
		s.auditUserRoleAssignment(ctx, rid, "user_role.assigned", userID, roleType, tenantID, companyID, prevRole)
		platformauth.PublishRBACPolicyInvalidation(ctx, "")
		s.revokeAccessTokens(ctx, userID)
		return true, nil
	}
	if found, err := reassign(existing); found {
		return err
	}

	// The first assignment in the tenant is the default; a company-scoped
	// caller's list hides other companies' rows, so ask across the tenant.
	isDefault := len(existing) == 0
	if isDefault && strings.TrimSpace(tenantID) != "" {
		held, err := defaultHeldElsewhere(ctx, repo, userID, tenantID, "")
		if err != nil {
			return err
		}
		isDefault = !held
	}
	payload := map[string]any{
		"id":             uuid.New().String(),
		"auth_user_id":   userID,
		"role_type":      roleType,
		"base_role_type": roleType,
		"is_active":      true,
		"is_default":     isDefault,
		"status":         "active",
	}
	if setRoleID && roleID != "" {
		payload["role_id"] = roleID
	}
	if tenantID != "" {
		payload["tenant_id"] = tenantID
	}
	if companyID != "" {
		payload["company_id"] = companyID
	}
	if _, err = repo.Create(mutationCtx, "UserRole", payload); err != nil {
		// A concurrent request can create the same row between the lookup
		// and this insert (unique violation); retry as an update.
		if pgerr.IsUniqueConflict(err) {
			if refreshed, _, listErr := repo.List(ctx, "UserRole", map[string]any{"auth_user_id": userID}, res.Size, res.Offset); listErr == nil {
				if found, updateErr := reassign(refreshed); found {
					return updateErr
				}
			}
		}
		return err
	}
	s.auditUserRoleAssignment(ctx, conv.AsString(payload["id"]), "user_role.assigned", userID, roleType, tenantID, companyID, "")
	platformauth.PublishRBACPolicyInvalidation(ctx, "")
	return nil
}

// assignmentToReuse picks the user's row for a tenant and company: the
// administratively active one (only one may be active there), else the first
// revoked or pending one, which is reactivated.
func assignmentToReuse(rows []map[string]any, tenantID, companyID string) map[string]any {
	var first map[string]any
	for _, row := range rows {
		if conv.AsString(row["tenant_id"]) != tenantID || conv.AsString(row["company_id"]) != companyID {
			continue
		}
		if userRoleAdministrativelyActive(row) {
			return row
		}
		if first == nil {
			first = row
		}
	}
	return first
}
