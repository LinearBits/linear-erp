package rbac

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxUserAccessSummaryUsers = 500

func (s *Service) ListUserAccessSummaries(ctx context.Context, req types.UserAccessSummaryRequest) (types.UserAccessSummaryResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return types.UserAccessSummaryResponse{}, err
	}
	if resolved.Scope.IsCustomer() {
		return types.UserAccessSummaryResponse{}, apperr.Forbidden("user access is restricted to staff")
	}
	if resolved.TenantID == "" {
		return types.UserAccessSummaryResponse{}, apperr.BadRequest("an active tenant is required to list user access")
	}
	allCompanies := tenant.IsTenantAdminRole(resolved.Role) || resolved.Scope.IsSetupAdmin()
	if !allCompanies && resolved.CompanyID == "" {
		return types.UserAccessSummaryResponse{}, apperr.BadRequest("an active company is required to list user access")
	}
	if len(req.UserIDs) > maxUserAccessSummaryUsers {
		return types.UserAccessSummaryResponse{}, apperr.Validation("too many users for an access summary")
	}

	ctx = tenant.WithScope(ctx, resolved.Scope)
	if err := authcore.CheckPermission(ctx, "user", authcore.ActionView); err != nil {
		return types.UserAccessSummaryResponse{}, err
	}
	userIDs := make([]string, 0, len(req.UserIDs))
	for _, raw := range req.UserIDs {
		if id := strings.TrimSpace(raw); id != "" {
			userIDs = append(userIDs, id)
		}
	}
	slices.Sort(userIDs)
	userIDs = slices.Compact(userIDs)
	assignmentFields := access.ReadableFields(ctx, "userrole", "auth_user_id", "company_id", "role_id", "role_type", "role_name", "warehouse_ids")
	if len(userIDs) == 0 || !slices.Contains(assignmentFields, "auth_user_id") {
		return types.UserAccessSummaryResponse{Items: []types.UserAccessSummary{}}, nil
	}
	items, err := s.accessSummaries.List(ctx, repository.UserAccessSummaryFilter{
		TenantID:         resolved.TenantID,
		CompanyID:        resolved.CompanyID,
		AllCompanies:     allCompanies,
		UserIDs:          userIDs,
		AssignmentFields: assignmentFields,
		RoleFields:       access.ReadableDirectoryFields(ctx, "role", "name"),
	})
	if err != nil {
		return types.UserAccessSummaryResponse{}, s.logInfraError(ctx, "list_user_access_summaries", err)
	}
	return types.UserAccessSummaryResponse{Items: items}, nil
}
