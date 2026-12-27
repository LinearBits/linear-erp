package rbac

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy/rowpolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) prepareUserRoleAssignment(
	ctx context.Context,
	req authtypes.AssignUserRoleRequest,
) (preparedRoleAssignment, error) {
	if strings.TrimSpace(req.RoleType) == "" {
		return preparedRoleAssignment{}, apperr.BadRequest("invalid role type")
	}
	roleType := normalizeRoleType(req.RoleType)
	if roleType == "platform_admin" {
		return preparedRoleAssignment{}, authtypes.ErrCannotAssignRole
	}
	if platformauth.AssignmentLevel(roleType) >= 999 {
		return preparedRoleAssignment{}, apperr.Validation("unknown role type")
	}

	requestedScope := strings.ToLower(strings.TrimSpace(req.Scope))
	if requestedScope == "" {
		requestedScope = "company"
	}
	if requestedScope != "company" && requestedScope != "tenant" {
		return preparedRoleAssignment{}, apperr.Validation("scope must be company or tenant")
	}
	if tenantWideAssignmentRole(roleType) && requestedScope != "tenant" {
		return preparedRoleAssignment{}, apperr.Validation("tenant administrator roles must be tenant scoped")
	}
	if !tenantWideAssignmentRole(roleType) && requestedScope == "tenant" {
		return preparedRoleAssignment{}, apperr.Validation("company role must be company scoped")
	}

	resolved, err := platformauth.VerifyAccess(ctx, "accesscontrol", platformauth.ActionManage, req.TenantID, "")
	if err != nil {
		return preparedRoleAssignment{}, err
	}
	if requestedScope == "tenant" {
		if !canChangeAssignmentDefaults(resolved) {
			return preparedRoleAssignment{}, apperr.Forbidden("tenant administrator access is required for tenant-wide roles")
		}
		if strings.TrimSpace(req.CompanyID) != "" {
			return preparedRoleAssignment{}, apperr.Validation("tenant-scoped roles cannot include company_id")
		}
		resolved.CompanyID = ""
	} else {
		companyID := strings.TrimSpace(req.CompanyID)
		if companyID == "" {
			companyID = strings.TrimSpace(resolved.CompanyID)
		}
		if companyID == "" {
			return preparedRoleAssignment{}, apperr.Validation("company context is required for company-scoped roles")
		}
		if companyID != strings.TrimSpace(resolved.CompanyID) {
			if !canChangeAssignmentDefaults(resolved) {
				return preparedRoleAssignment{}, apperr.Forbidden("cannot assign a role outside the caller's company")
			}
			var companyTenantID string
			var companyErr error
			companyTenantID, companyErr = s.users.GetCompanyTenantID(ctx, companyID)
			if companyErr != nil || strings.TrimSpace(companyTenantID) == "" ||
				strings.TrimSpace(companyTenantID) != strings.TrimSpace(resolved.TenantID) {
				return preparedRoleAssignment{}, apperr.NotFound("company", companyID)
			}
			resolved.CompanyID = companyID
		} else {
			resolved.CompanyID = companyID
		}
	}

	metadata, err := normalizeAssignmentMetadata(
		req.IsActive,
		req.IsDefault,
		req.Status,
		req.ApprovalNote,
		req.ValidFrom,
		req.ExpiresAt,
		time.Now().UTC(),
		true,
	)
	if err != nil {
		return preparedRoleAssignment{}, err
	}
	if metadata.isDefault != nil && *metadata.isDefault && !assignmentMetadataEffective(metadata, time.Now().UTC()) {
		return preparedRoleAssignment{}, apperr.Validation("default assignment must be currently effective")
	}
	if metadata.isActive && !rolelevel.CanGrant(access.GrantingRole(ctx), roleType) {
		return preparedRoleAssignment{}, authtypes.ErrCannotAssignRole
	}
	if req.IsDefault != nil && *req.IsDefault && !canChangeAssignmentDefaults(resolved) {
		return preparedRoleAssignment{}, apperr.Forbidden("tenant administrator access is required to change the default role")
	}

	userID := strings.TrimSpace(req.UserID)
	if userID == "" {
		return preparedRoleAssignment{}, apperr.Validation("user_id is required")
	}
	if err := refuseOwnRoles(ctx, userID); err != nil {
		return preparedRoleAssignment{}, err
	}
	mutationCtx := tenant.WithScope(ctx, resolved.Scope)
	user, err := s.users.FindByID(mutationCtx, userID)
	if err != nil || user == nil {
		return preparedRoleAssignment{}, apperr.NotFoundMsg("target user not found")
	}
	if err := validateUserTenant(user, resolved.TenantID, "target"); err != nil {
		return preparedRoleAssignment{}, err
	}
	roleID := strings.TrimSpace(req.RoleID)
	role, err := s.assignableRole(mutationCtx, roleID, roleType, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return preparedRoleAssignment{}, err
	}
	branches, err := s.assignableBranches(mutationCtx, req.WarehouseIDs, roleType, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return preparedRoleAssignment{}, err
	}
	if err := role.requireBranches(branches); err != nil {
		return preparedRoleAssignment{}, err
	}
	if err := refuseWiderBranches(ctx, branches); err != nil {
		return preparedRoleAssignment{}, err
	}
	return preparedRoleAssignment{
		req: req, resolved: resolved, metadata: metadata, role: role, branches: branches, userID: userID,
	}, nil
}

func (s *Service) commitUserRoleAssignment(
	ctx context.Context,
	req authtypes.AssignUserRoleRequest,
) (roleAssignmentMutation, error) {
	var prepared preparedRoleAssignment
	var mutation roleAssignmentMutation
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var prepareErr error
		prepared, prepareErr = s.prepareUserRoleAssignment(txCtx, req)
		if prepareErr != nil {
			return prepareErr
		}
		mutation, prepareErr = s.assignPreparedRoleInTx(txCtx, prepared)
		if prepareErr != nil {
			return prepareErr
		}
		if err := s.carryTillRole(txCtx, mutation.previous, mutation.assignment); err != nil {
			return err
		}
		return s.ensureAssigneeEmployee(txCtx, mutation.assignment)
	})
	if err != nil {
		return roleAssignmentMutation{}, err
	}
	s.auditAssignmentMutation(
		ctx,
		mutation.assignment,
		"user_role.assigned",
		mutation.previous,
		mutation.defaultChanges,
	)
	platformauth.PublishRBACPolicyInvalidation(tenant.WithRowScope(ctx, mutation.assignment), "")
	s.revokeAssignmentHolderTokens(ctx, mutation.assignment)
	return mutation, nil
}

func (s *Service) assignPreparedRoleInTx(
	txCtx context.Context,
	prepared preparedRoleAssignment,
) (roleAssignmentMutation, error) {
	var mutation roleAssignmentMutation
	err := entitlements.AdmitPeople(txCtx, prepared.resolved.TenantID, func() error {
		var err error
		if mutation, err = s.givePreparedRole(txCtx, prepared); err != nil {
			return err
		}
		return announceRole(txCtx, mutation.previous, mutation.assignment)
	})
	return mutation, err
}

func (s *Service) givePreparedRole(
	txCtx context.Context,
	prepared preparedRoleAssignment,
) (roleAssignmentMutation, error) {
	txCtx = tenant.WithScope(txCtx, prepared.resolved.Scope)
	txCtx = rowpolicy.WithGovernedMutation(txCtx, "UserRole")
	repo := s.crud
	rows, _, err := repo.ListForUpdate(
		txCtx,
		"UserRole",
		map[string]any{"member_id": prepared.userID, "tenant_id": prepared.resolved.TenantID},
		maxRoleAssignmentRows,
		0,
	)
	if err != nil {
		return roleAssignmentMutation{}, err
	}
	if _, err := s.assignableRole(
		txCtx,
		prepared.role.roleID,
		prepared.role.roleType,
		prepared.resolved.TenantID,
		prepared.resolved.CompanyID,
	); err != nil {
		return roleAssignmentMutation{}, err
	}

	// The role is added to the ones the person has. Giving the same role again
	// updates that assignment.
	scopeRows := assignmentRowsForScope(rows, prepared.resolved.TenantID, prepared.resolved.CompanyID)
	var target map[string]any
	held := 0
	for _, row := range scopeRows {
		active := userRoleAdministrativelyActive(row)
		if active {
			held++
		}
		if target != nil || active != prepared.metadata.isActive ||
			(!active && normalizeAssignmentStatus(conv.AsString(row["status"])) != prepared.metadata.status) {
			continue
		}
		same, sameErr := s.givesRole(txCtx, row, prepared.role)
		if sameErr != nil {
			return roleAssignmentMutation{}, sameErr
		}
		if same {
			target = row
		}
	}
	if target == nil && prepared.metadata.isActive && held >= maxRolesPerCompany {
		return roleAssignmentMutation{}, apperr.Validation("a person can have at most 10 roles in one company; remove one first")
	}

	payload := assignmentMetadataPayload(prepared.metadata)
	setAssignmentRole(payload, prepared.role.roleType, prepared.role.roleID)
	payload["warehouse_ids"] = prepared.branches
	mutation := roleAssignmentMutation{}
	if target != nil {
		mutation.previous = cloneAssignment(target)
		previousRole := normalizeRoleType(conv.AsString(target["role_type"]))
		if userRoleAdministrativelyActive(target) && !callerCanMutateExistingRole(txCtx, previousRole) {
			return roleAssignmentMutation{}, authtypes.ErrCannotAssignRole
		}
		if limitErr := refuseWiderBranches(txCtx, rowBranches(target)); limitErr != nil {
			return roleAssignmentMutation{}, limitErr
		}
		wasEffective := userRoleAssignmentActiveAt(target, time.Now().UTC())
		willBeEffective := assignmentMetadataEffective(prepared.metadata, time.Now().UTC())
		if wasEffective && tenantWideAssignmentRole(assignmentRoleType(target)) {
			requiredUntil, hasExpiry := assignmentTime(prepared.metadata.expiresAt)
			if !tenantWideAssignmentRole(prepared.role.roleType) || !willBeEffective || hasExpiry {
				if protectErr := ensureTenantAdminContinuity(
					txCtx,
					repo,
					conv.AsString(target["id"]),
					prepared.resolved.TenantID,
					requiredUntil,
				); protectErr != nil {
					return roleAssignmentMutation{}, protectErr
				}
			}
		}
		if prepared.metadata.isDefault != nil && *prepared.metadata.isDefault && prepared.metadata.isActive {
			changedIDs, clearErr := clearOtherDefaultAssignments(txCtx, repo, target)
			if clearErr != nil {
				return roleAssignmentMutation{}, clearErr
			}
			mutation.defaultChanges = append(mutation.defaultChanges, changedIDs...)
		}
		updated, updateErr := repo.Update(txCtx, "UserRole", conv.AsString(target["id"]), payload)
		if updateErr != nil {
			return roleAssignmentMutation{}, updateErr
		}
		mutation.assignment = updated
		if prepared.metadata.isActive {
			changedIDs, defaultErr := s.ensureActiveDefaultAssignment(txCtx, repo, updated, prepared.resolved)
			if defaultErr != nil {
				return roleAssignmentMutation{}, defaultErr
			}
			mutation.defaultChanges = append(mutation.defaultChanges, changedIDs...)
			mutation.assignment, updateErr = repo.Get(txCtx, "UserRole", conv.AsString(updated["id"]))
			return mutation, updateErr
		}
		return mutation, nil
	}

	payload["id"] = uuid.NewString()
	payload["member_id"] = prepared.userID
	payload["assigned_by"] = strings.TrimSpace(prepared.resolved.UserID)
	payload["assigned_date"] = time.Now().UTC()
	if prepared.resolved.TenantID != "" {
		payload["tenant_id"] = prepared.resolved.TenantID
	}
	if prepared.resolved.CompanyID != "" {
		payload["company_id"] = prepared.resolved.CompanyID
	}
	if prepared.metadata.isDefault != nil && *prepared.metadata.isDefault && prepared.metadata.isActive {
		changedIDs, clearErr := clearOtherDefaultAssignments(txCtx, repo, payload)
		if clearErr != nil {
			return roleAssignmentMutation{}, clearErr
		}
		mutation.defaultChanges = append(mutation.defaultChanges, changedIDs...)
	}
	if tenantWideAssignmentRole(prepared.role.roleType) {
		requiredUntil, hasExpiry := assignmentTime(prepared.metadata.expiresAt)
		if !assignmentMetadataEffective(prepared.metadata, time.Now().UTC()) || hasExpiry {
			if protectErr := ensureTenantAdminContinuity(
				txCtx,
				repo,
				"",
				prepared.resolved.TenantID,
				requiredUntil,
			); protectErr != nil {
				return roleAssignmentMutation{}, protectErr
			}
		}
	}
	created, createErr := repo.Create(txCtx, "UserRole", payload)
	if createErr != nil {
		return roleAssignmentMutation{}, createErr
	}
	mutation.assignment = created
	if prepared.metadata.isActive {
		changedIDs, defaultErr := s.ensureActiveDefaultAssignment(txCtx, repo, created, prepared.resolved)
		if defaultErr != nil {
			return roleAssignmentMutation{}, defaultErr
		}
		mutation.defaultChanges = append(mutation.defaultChanges, changedIDs...)
		mutation.assignment, createErr = repo.Get(txCtx, "UserRole", conv.AsString(created["id"]))
		return mutation, createErr
	}
	return mutation, nil
}

// ensureAssigneeEmployee gives the holder of an active company role an
// employee record in that company, as accepting an invitation does: a member
// given a role in a second company can then work its till.
func (s *Service) ensureAssigneeEmployee(ctx context.Context, assignment map[string]any) error {
	companyID := strings.TrimSpace(conv.AsString(assignment["company_id"]))
	if companyID == "" || !userRoleAdministrativelyActive(assignment) {
		return nil
	}
	return authrepo.EnsureCompanyEmployee(ctx, s.crud, s.users,
		conv.AsString(assignment["member_id"]), conv.AsString(assignment["tenant_id"]), companyID,
		normalizeRoleType(conv.AsString(assignment["role_type"])))
}
