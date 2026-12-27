package rbac

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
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
	if !tenant.IsPlatformAdminRole(callerRole) && !resolved.HasRole(mayListUserRoles) {
		return nil, apperr.Forbidden("insufficient permissions to list user roles")
	}

	userID := req.UserID
	if userID == "" {
		userID = req.UserIDAlt
	}
	if strings.TrimSpace(userID) == "" {
		return nil, apperr.Validation("user_id is required")
	}

	filters := map[string]any{"member_id": userID}
	if resolved.TenantID != "" {
		filters["tenant_id"] = resolved.TenantID
	}

	repo := s.crud
	res := pagination.Resolve(1, 100)
	roles, _, err := repo.List(ctx, "UserRole", filters, res.Size, res.Offset)
	if err != nil {
		return nil, apperr.Internal("get user roles", err)
	}
	names, err := s.customRoleNames(ctx, roles)
	if err != nil {
		return nil, err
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
			UserID:    conv.AsString(role["member_id"]),
			RoleType:  conv.AsString(role["role_type"]),
			TenantID:  roleTenantID,
			CompanyID: roleCompanyID,
			IsActive:  conv.ToBool(role["is_active"]),
			IsDefault: conv.ToBool(role["is_default"]),
			RoleID:    conv.AsString(role["role_id"]),
			RoleName:  names[conv.AsString(role["role_id"])],
			Status:    conv.AsString(role["status"]),

			WarehouseIDs: conv.AsStringList(role["warehouse_ids"]),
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

// customRoleNames names the custom roles the assignment rows refer to, by id.
func (s *Service) customRoleNames(ctx context.Context, assignments []map[string]any) (map[string]string, error) {
	var ids []any
	names := map[string]string{}
	for _, row := range assignments {
		id := strings.TrimSpace(conv.AsString(row["role_id"]))
		if _, seen := names[id]; id != "" && !seen {
			names[id] = ""
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return names, nil
	}
	res := pagination.Resolve(1, 100)
	roles, _, err := s.crud.List(ctx, "Role", map[string]any{"id": map[string]any{"$in": ids}}, res.Size, res.Offset)
	if err != nil {
		return nil, apperr.Internal("name the roles of a user", err)
	}
	for _, role := range roles {
		names[conv.AsString(role["id"])] = strings.TrimSpace(conv.AsString(role["name"]))
	}
	return names, nil
}

// ChangeUserRole turns one role of the person in the caller's company into
// toRole. fromRole names which one; it may be empty when they have only one.
func (s *Service) ChangeUserRole(ctx context.Context, userID, fromRole, toRole, tenantID string) (authtypes.AuthActionResponse, error) {
	none := authtypes.AuthActionResponse{}
	resolved, err := platformauth.VerifyAccess(ctx, "accesscontrol", platformauth.ActionManage, tenantID, "")
	if err != nil {
		return none, err
	}
	if strings.TrimSpace(toRole) == "" {
		return none, apperr.Validation("to_role is required")
	}
	filters := map[string]any{"member_id": userID, "tenant_id": resolved.TenantID}
	if fromRole = strings.TrimSpace(fromRole); fromRole != "" {
		filters["role_type"] = normalizeRoleType(fromRole)
	}
	rows, _, err := s.crud.List(ctx, "UserRole", filters, maxRoleAssignmentRows, 0)
	if err != nil {
		return none, err
	}
	to := normalizeRoleType(toRole)
	row, several := assignmentToReuse(rows, resolved.TenantID, resolved.CompanyID, to)
	switch {
	case several:
		return none, errSeveralRoles()
	case row != nil:
		return s.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
			AssignmentID: conv.AsString(row["id"]), RoleType: &to,
		})
	case fromRole != "":
		return none, apperr.NotFoundMsg("this person does not have that role in this company")
	}
	return s.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{UserID: userID, RoleType: to, TenantID: resolved.TenantID})
}

// FindActiveUserRole returns the user's role row of roleType that is in
// effect now, or nil when there is none. user_roles keys the account by
// member_id. A non-empty companyID limits the match to that company's
// assignment or a tenant-wide one (no company).
func (s *Service) FindActiveUserRole(ctx context.Context, userID, tenantID, companyID, roleType string) (map[string]any, error) {
	filters := map[string]any{"member_id": userID, "role_type": roleType}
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

// EnsureUserRole makes roleType the user's one role in the company (or
// workspace): the first role is created, a single other one is changed to it.
// Somebody with several roles keeps them, and the caller is told to choose
// which one to change.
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
	existing, _, err := repo.List(ctx, "UserRole", map[string]any{"member_id": userID}, res.Size, res.Offset)
	if err != nil {
		return err
	}
	mutationCtx := rowpolicy.WithGovernedMutation(ctx, "UserRole")

	// Somebody a branch manager adds works in that manager's branches.
	branches, limited := callerBranches(ctx)
	if !limited {
		branches = []string{}
	} else if len(branches) == 0 {
		return apperr.Forbidden("your own role covers no branch, so you cannot give roles")
	}

	// reassign moves the user's assignment for this tenant and company to
	// roleType; it reports false when the user has none there.
	reassign := func(rows []map[string]any) (bool, error) {
		r, several := assignmentToReuse(rows, tenantID, companyID, roleType)
		if several {
			return true, errSeveralRoles()
		}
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
		if limited {
			if !userRoleAdministrativelyActive(r) {
				r["warehouse_ids"] = branches
			}
			if err := refuseWiderBranches(ctx, rowBranches(r)); err != nil {
				return true, err
			}
		}
		updates := map[string]any{
			"role_type": roleType, "base_role_type": roleType,
			"is_active": true, "status": "active", "valid_from": nil, "expires_at": nil,
		}
		if !userRoleAdministrativelyActive(r) {
			updates["warehouse_ids"] = branches
		}
		if setRoleID {
			updates["role_id"] = nullableRoleID(roleID)
		} else if !sameRole {
			updates["role_id"] = nil
		}
		if err := s.withinPlan(mutationCtx, tenantID, func(ctx context.Context) error {
			updated, err := repo.Update(ctx, "UserRole", rid, updates)
			if err != nil {
				return err
			}
			return announceRole(ctx, r, updated)
		}); err != nil {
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
		"member_id":      userID,
		"role_type":      roleType,
		"base_role_type": roleType,
		"is_active":      true,
		"is_default":     isDefault,
		"status":         "active",
		"warehouse_ids":  branches,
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
	if err = s.withinPlan(mutationCtx, tenantID, func(ctx context.Context) error {
		created, err := repo.Create(ctx, "UserRole", payload)
		if err != nil {
			return err
		}
		return announceRole(ctx, nil, created)
	}); err != nil {
		// A concurrent request can create the same row between the lookup
		// and this insert (unique violation); retry as an update.
		if pgerr.IsUniqueConflict(err) && !entitlements.IsLimit(err) {
			if refreshed, _, listErr := repo.List(ctx, "UserRole", map[string]any{"member_id": userID}, res.Size, res.Offset); listErr == nil {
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

// withinPlan runs write, which gives somebody a role, in a transaction that is
// refused when the workspace's plan covers no more people.
func (s *Service) withinPlan(ctx context.Context, tenantID string, write func(context.Context) error) error {
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return entitlements.AdmitPeople(txCtx, tenantID, func() error { return write(txCtx) })
	})
}

// assignmentToReuse picks the user's row for a tenant and company to become
// roleType: the active one that already is, else the only active one, else the
// first revoked or pending one, which is reactivated. several is true when the
// user has more than one active role there and none is roleType.
func assignmentToReuse(rows []map[string]any, tenantID, companyID, roleType string) (reuse map[string]any, several bool) {
	var active, idle map[string]any
	for _, row := range rows {
		if conv.AsString(row["tenant_id"]) != tenantID || conv.AsString(row["company_id"]) != companyID {
			continue
		}
		if !userRoleAdministrativelyActive(row) {
			if idle == nil {
				idle = row
			}
			continue
		}
		if strings.EqualFold(strings.TrimSpace(conv.AsString(row["role_type"])), roleType) && userRoleAssignmentActive(row) {
			return row, false
		}
		several = active != nil
		if active == nil {
			active = row
		}
	}
	if several {
		return nil, true
	}
	if active != nil {
		return active, false
	}
	return idle, false
}

func errSeveralRoles() error {
	return apperr.Conflict("this person has several roles in this company; change them one by one under Access → People").
		WithDetails(map[string]any{"field": "role", "reason": "several_roles"})
}
