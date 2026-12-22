package rbac

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) ListRoleAssignments(ctx context.Context, req types.RoleAssignmentDirectoryRequest) (types.RoleAssignmentDirectoryResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return types.RoleAssignmentDirectoryResponse{}, err
	}
	if resolved.Scope.IsCustomer() {
		return types.RoleAssignmentDirectoryResponse{}, apperr.Forbidden("role assignments are restricted to staff")
	}
	roleType := strings.ToLower(strings.TrimSpace(resolved.Role))
	companyID := resolved.CompanyID
	if tenant.IsPlatformAdminRole(roleType) || roleType == "tenant_admin" || roleType == "setup_admin" {
		companyID = ""
	} else if companyID == "" {
		return types.RoleAssignmentDirectoryResponse{}, apperr.BadRequest("an active company is required to list role assignments")
	}
	if resolved.TenantID == "" {
		return types.RoleAssignmentDirectoryResponse{}, apperr.BadRequest("an active tenant is required to list role assignments")
	}
	status := strings.TrimSpace(req.Status)
	switch status {
	case "":
		status = "all"
	case "all", "active", "pending", "inactive":
	default:
		return types.RoleAssignmentDirectoryResponse{}, apperr.Validation("invalid assignment status")
	}
	if len(req.RoleTypes) > 100 {
		return types.RoleAssignmentDirectoryResponse{}, apperr.Validation("too many role search matches")
	}

	ctx = tenant.WithScope(ctx, resolved.Scope)
	if err := authcore.CheckPermission(ctx, "userrole", authcore.ActionView); err != nil {
		return types.RoleAssignmentDirectoryResponse{}, err
	}
	companyFilters := authcore.ApplyDataScopeToFilters(ctx, "company", nil)
	visibleCompanyID, _ := companyFilters["id"].(string)
	result, err := s.directory.List(ctx, repository.RoleAssignmentDirectoryFilter{
		TenantID:         resolved.TenantID,
		CompanyID:        companyID,
		VisibleCompanyID: visibleCompanyID,
		Status:           status,
		Search:           strings.TrimSpace(req.Search),
		RoleTypes:        req.RoleTypes,
		Pagination:       pagination.ResolveWithMax(req.Page, req.Size, 100),
		AssignmentFields: access.ReadableFields(ctx, "userrole", "id", "auth_user_id", "tenant_id", "company_id",
			"role_id", "role_type", "status", "is_active", "approval_note", "valid_from", "expires_at", "warehouse_ids"),
		UserFields:    access.ReadableDirectoryFields(ctx, "user", "full_name", "email"),
		RoleFields:    access.ReadableDirectoryFields(ctx, "role", "name"),
		CompanyFields: access.ReadableDirectoryFields(ctx, "company", "name"),
	})
	if err != nil {
		return types.RoleAssignmentDirectoryResponse{}, s.logInfraError(ctx, "list_role_assignments", err)
	}
	return result, nil
}
