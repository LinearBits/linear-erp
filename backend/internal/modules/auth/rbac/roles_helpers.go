package rbac

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func callerCanMutateExistingRole(ctx context.Context, existingRole string) bool {
	scope := tenant.FromContext(ctx)
	if tenant.IsPlatformAdminRole(scope.Role) || scope.IsSetupAdmin() {
		return true
	}
	existingRole = strings.ToLower(strings.TrimSpace(existingRole))
	return existingRole != "" && rolelevel.CanAssign(access.GrantingRole(ctx), existingRole)
}

func validateUserTenant(user *types.User, tenantID, label string) error {
	tenantID = strings.TrimSpace(tenant.SanitizeID(tenantID))
	if tenantID == "" {
		return apperr.Validation("tenant context required for role assignment")
	}
	if user == nil || strings.TrimSpace(user.TenantID) != tenantID {
		return apperr.NotFoundMsg(label + " user not found")
	}
	return nil
}

func userRoleAssignmentActive(role map[string]any) bool {
	return userRoleAssignmentActiveAt(role, time.Now().UTC())
}

func nullableRoleID(roleID string) any {
	if roleID == "" {
		return nil
	}
	return roleID
}

func (s *Service) auditUserRoleAssignment(
	ctx context.Context,
	rowID, action, userID, roleType, tenantID, companyID, previousRole string,
) {
	s.audit.Write(ctx, "UserRole", rowID, action, map[string]any{
		"member_id":     userID,
		"role_type":     roleType,
		"tenant_id":     tenantID,
		"company_id":    companyID,
		"previous_role": previousRole,
	})
}
