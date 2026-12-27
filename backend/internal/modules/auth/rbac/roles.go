package rbac

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/setupadmin"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ValidateSecurityAction checks whether a user's effective role grants the
// permission required for the requested action (e.g. void_sale requires manager+).
func (s *Service) ValidateSecurityAction(
	ctx context.Context,
	req authtypes.ValidateSecurityActionRequest,
) (authtypes.AuthActionResponse, error) {
	ctx = logging.WithOperation(ctx, "auth", "ValidateSecurityAction")
	userID := req.UserID
	if userID == "" {
		return authtypes.AuthActionResponse{}, apperr.Validation("userId is required")
	}
	action := req.Action
	if action == "" {
		return authtypes.AuthActionResponse{}, apperr.Validation("action is required")
	}

	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	callerID := strings.TrimSpace(resolved.UserID)
	if callerID == "" {
		return authtypes.AuthActionResponse{}, apperr.Unauthorized("unauthenticated")
	}
	targetID := strings.TrimSpace(userID)
	if !strings.EqualFold(targetID, callerID) {
		if _, err := platformauth.VerifyAccess(ctx, "employee", platformauth.ActionView, "", ""); err != nil {
			return authtypes.AuthActionResponse{}, err
		}
	}

	if _, err := s.users.FindByID(ctx, userID); err != nil {
		return authtypes.AuthActionResponse{}, apperr.NotFoundMsg("user not found")
	}

	identity, err := s.users.GetResolvedRoleIdentity(ctx, userID)
	if err != nil {
		return authtypes.AuthActionResponse{}, apperr.Internal("resolve role identity", err)
	}
	// A user with no role in the tenant may do nothing (the check fails closed).
	role := ""
	resource, rbacAction := securityActionToPermission(action)
	allowed := false
	if identity != nil && identity.RoleType != "" {
		role = identity.RoleType
		// Any of the person's roles that allows the action is enough.
		for _, g := range identity.Grants() {
			if platformauth.CheckPermissionForRole(ctx, g.Role, g.RoleID, g.BaseRoleType, resource, rbacAction) {
				allowed, role = true, g.Role
				break
			}
		}
	}

	result := map[string]any{
		"valid":   allowed,
		"allowed": allowed,
		"userId":  userID,
		"action":  action,
		"role":    role,
	}
	if !allowed {
		result["requires_approval"] = true
		result["reason"] = fmt.Sprintf("role '%s' lacks permission for %s.%s", role, resource, rbacAction)
	}
	return authtypes.AuthActionResponse{Success: true, Data: result}, nil
}

// BulkUpdateUserRoles sets the role for multiple users in a single call.
func (s *Service) BulkUpdateUserRoles(
	ctx context.Context,
	req authtypes.BulkUpdateUserRolesRequest,
) (authtypes.AuthActionResponse, error) {
	ctx = logging.WithOperation(ctx, "auth", "BulkUpdateUserRoles")
	resolved, err := platformauth.VerifyAccess(ctx, "accesscontrol", platformauth.ActionManage, "", "")
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	callerRole := access.GrantingRole(ctx)

	var updated int
	var failed []map[string]any
	userCache := make(map[string]*authtypes.User, len(req.Updates))
	for _, u := range req.Updates {
		userID, role := u.UserID, u.Role
		if userID == "" || role == "" {
			failed = append(failed, map[string]any{"user_id": userID, "error": "user_id and role are required"})
			continue
		}
		if !canManageRoles(callerRole) {
			failed = append(
				failed,
				map[string]any{"user_id": userID, "role": role, "error": "caller cannot assign this role"},
			)
			continue
		}
		if !rolelevel.CanAssign(callerRole, normalizeRoleType(role)) {
			failed = append(
				failed,
				map[string]any{"user_id": userID, "role": role, "error": authtypes.ErrCannotAssignRole.Error()},
			)
			continue
		}
		if err := refuseOwnRoles(ctx, userID); err != nil {
			failed = append(failed, map[string]any{"user_id": userID, "role": role, "error": bulkRoleFailureMessage(ctx, userID, err)})
			continue
		}
		user, cached := userCache[userID]
		if !cached {
			var findErr error
			user, findErr = s.users.FindByID(ctx, userID)
			if findErr != nil && !errors.Is(findErr, authtypes.ErrUserNotFound) {
				failed = append(failed, map[string]any{"user_id": userID, "role": role, "error": bulkRoleFailureMessage(ctx, userID, findErr)})
				continue
			}
			if findErr != nil {
				user = nil
			}
			userCache[userID] = user
		}
		if user == nil {
			failed = append(failed, map[string]any{"user_id": userID, "error": "target user not found"})
			continue
		}
		if tenantErr := validateUserTenant(user, resolved.TenantID, "target"); tenantErr != nil {
			failed = append(failed, map[string]any{"user_id": userID, "error": tenantErr.Error()})
			continue
		}
		// Scope the grant to the caller's resolved company (matching AssignUserRole),
		// not tenant-wide: a company-scoped admin must not mint cross-company grants.
		if err := s.EnsureUserRole(ctx, userID, role, resolved.TenantID, resolved.CompanyID); err != nil {
			failed = append(failed, map[string]any{"user_id": userID, "error": bulkRoleFailureMessage(ctx, userID, err)})
			continue
		}
		updated++
	}
	out := map[string]any{"updated": updated}
	if len(failed) > 0 {
		out["failed"] = failed
	}
	return authtypes.AuthActionResponse{Success: true, Data: out}, nil
}

// bulkRoleFailureMessage is what a caller may read about one failed row: a
// refusal says why, anything else (a database error) is logged and stays
// generic.
func bulkRoleFailureMessage(ctx context.Context, userID string, err error) string {
	if apperr.IsClientStatus(err) {
		return apperr.ClientMessage(err)
	}
	logging.InfraEvent(ctx, slog.LevelError, "auth.bulk_role_update.failed",
		slog.String("user_id", userID),
		logging.ErrorAttr(err),
	)
	return "role update failed"
}

// ValidatePermission returns whether a given role is allowed to perform an
// action on a resource. Supports custom roles via the optional role_id and
// base_role_type request fields.
func (s *Service) ValidatePermission(
	ctx context.Context,
	req authtypes.ValidatePermissionRequest,
) (authtypes.AuthActionResponse, error) {
	role := req.Role
	resource := req.Resource
	action := req.Action

	if role == "" || resource == "" || action == "" {
		return authtypes.AuthActionResponse{}, apperr.Validation("role, resource, and action are required")
	}

	if err := platformauth.CheckPermission(ctx, "role", platformauth.ActionView); err != nil {
		return authtypes.AuthActionResponse{}, err
	}

	allowed := platformauth.CheckPermissionForRole(
		ctx,
		role,
		req.RoleID,
		req.BaseRoleType,
		resource,
		platformauth.Action(action),
	)
	return authtypes.AuthActionResponse{
		Success: true,
		Data: map[string]any{
			"is_allowed": allowed,
			"role":       role,
			"resource":   resource,
			"action":     action,
		},
	}, nil
}

// AssignTenantAdmin promotes a user to the tenant_admin role.
func (s *Service) AssignTenantAdmin(ctx context.Context, userID string) (authtypes.AuthActionResponse, error) {
	return s.assignTenantAdmin(ctx, userID, false)
}

// BootstrapAssignTenantAdmin promotes the signed-in user during dev setup-admin
// when ALLOW_SETUP_ADMIN is enabled and the caller has no assignable role yet.
func (s *Service) BootstrapAssignTenantAdmin(ctx context.Context, userID string) (authtypes.AuthActionResponse, error) {
	return s.assignTenantAdmin(ctx, userID, true)
}

func (s *Service) assignTenantAdmin(ctx context.Context, userID string, bootstrap bool) (authtypes.AuthActionResponse, error) {
	ctx = logging.WithOperation(ctx, "auth", "AssignTenantAdmin")
	var resolved tenant.ResolvedScope
	var err error
	if bootstrap {
		if !setupadmin.Enabled() {
			return authtypes.AuthActionResponse{}, apperr.Forbidden("setup admin is not enabled")
		}
		resolved, err = tenant.ResolveScope(ctx, "", "")
		if err != nil {
			return authtypes.AuthActionResponse{}, err
		}
		if strings.TrimSpace(userID) == "" || userID != resolved.UserID {
			return authtypes.AuthActionResponse{}, apperr.Forbidden("setup admin may only promote the signed-in user")
		}
	} else {
		resolved, err = platformauth.VerifyAccess(ctx, "tenant", platformauth.ActionEdit, "", "")
		if err != nil {
			return authtypes.AuthActionResponse{}, err
		}
	}
	tenantID := tenant.SanitizeID(strings.TrimSpace(resolved.TenantID))

	if tenantID == "" {
		return authtypes.AuthActionResponse{}, apperr.Validation("tenant context required for tenant admin assignment")
	}

	if !bootstrap && !rolelevel.CanGrant(access.GrantingRole(ctx), "tenant_admin") {
		return authtypes.AuthActionResponse{}, authtypes.ErrCannotAssignRole
	}

	user, err := s.users.FindByID(ctx, userID)
	if err != nil || user == nil {
		return authtypes.AuthActionResponse{}, apperr.NotFoundMsg("target user not found")
	}
	if err := validateUserTenant(user, tenantID, "target"); err != nil {
		return authtypes.AuthActionResponse{}, err
	}

	repo := s.crud
	res := pagination.Resolve(1, 10)

	if bootstrap {
		activeRoles, _, listErr := repo.List(ctx, "UserRole", map[string]any{
			"member_id": userID,
			"tenant_id": tenantID,
			"is_active": true,
		}, res.Size, res.Offset)
		if listErr != nil {
			return authtypes.AuthActionResponse{}, s.logInfraError(ctx, "list.UserRole", listErr)
		}
		if len(activeRoles) > 0 {
			return authtypes.AuthActionResponse{}, apperr.Forbidden("setup admin requires zero existing roles in tenant")
		}
	}

	existing, _, err := repo.List(ctx, "UserRole", map[string]any{
		"member_id": userID,
		"tenant_id": tenantID,
	}, res.Size, res.Offset)
	if err != nil {
		return authtypes.AuthActionResponse{}, s.logInfraError(ctx, "list.UserRole", err)
	}

	resultStatus := "assigned"
	for _, existingRole := range existing {
		if strings.TrimSpace(conv.AsString(existingRole["company_id"])) != "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(conv.AsString(existingRole["role_type"])), "tenant_admin") && userRoleAssignmentActive(existingRole) {
			return authtypes.AuthActionResponse{
				Success: true,
				Data:    map[string]any{"role": "tenant_admin", "status": "existing"},
			}, nil
		}
		if strings.EqualFold(strings.TrimSpace(conv.AsString(existingRole["role_type"])), "tenant_admin") {
			resultStatus = "reactivated"
		} else {
			// Replacing another workspace-wide grant (an owner's) is a change,
			// not a new grant: it needs a rank above it.
			if !bootstrap && userRoleAssignmentActive(existingRole) &&
				!rolelevel.CanAssign(access.GrantingRole(ctx), normalizeRoleType(conv.AsString(existingRole["role_type"]))) {
				return authtypes.AuthActionResponse{}, authtypes.ErrCannotAssignRole
			}
			resultStatus = "updated"
		}
		break
	}

	if err := s.ensureUserRole(ctx, userID, "tenant_admin", "", tenantID, "", false); err != nil {
		return authtypes.AuthActionResponse{}, s.logInfraError(ctx, "ensure.UserRole", err)
	}

	if bootstrap {
		logging.DomainEvent(
			ctx, "auth.setup_admin.promoted",
			slog.String("user_id", userID),
			slog.String("tenant_id", tenantID),
		)
	}

	return authtypes.AuthActionResponse{
		Success: true,
		Data:    map[string]any{"role": "tenant_admin", "status": resultStatus},
	}, nil
}
