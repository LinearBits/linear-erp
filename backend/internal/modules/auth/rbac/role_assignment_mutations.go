package rbac

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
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

const maxRoleAssignmentRows = int32(5000)

// roleAssignmentPage is the most rows the entity repository returns per list.
const roleAssignmentPage = int32(1000)
const maxBulkRoleAssignments = 100

// maxRolesPerCompany bounds the roles one person holds in a company: every
// request carries them.
const maxRolesPerCompany = 10

type assignmentMetadata struct {
	isActive     bool
	isDefault    *bool
	status       string
	approvalNote *string
	validFrom    any
	expiresAt    any
}

type preparedRoleAssignment struct {
	req      authtypes.AssignUserRoleRequest
	resolved tenant.ResolvedScope
	metadata assignmentMetadata
	role     assignedRole
	branches []string
	userID   string
}

type roleAssignmentMutation struct {
	assignment     map[string]any
	previous       map[string]any
	defaultChanges []roleAssignmentDefaultChange
}

type roleAssignmentDefaultChange struct {
	previous map[string]any
	updated  map[string]any
}

func requireAssignmentID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", apperr.Validation("assignment_id is required")
	}
	return id, nil
}

func verifyManagedAssignmentAccess(ctx context.Context) (tenant.ResolvedScope, error) {
	return platformauth.VerifyAccess(ctx, "accesscontrol", platformauth.ActionManage, "", "")
}

func publishRoleAssignmentInvalidation(ctx context.Context, assignment map[string]any, seen map[string]struct{}) {
	tenantID := strings.TrimSpace(conv.AsString(assignment["tenant_id"]))
	if _, ok := seen[tenantID]; ok {
		return
	}
	platformauth.PublishRBACPolicyInvalidation(tenant.WithRowScope(ctx, assignment), "")
	seen[tenantID] = struct{}{}
}

func assignmentMutationResponse(updated map[string]any) authtypes.AuthActionResponse {
	return authtypes.AuthActionResponse{Success: true, Data: assignmentResponse(updated)}
}

func (s *Service) finishAssignmentMutation(
	ctx context.Context,
	updated, previous map[string]any,
	event string,
	defaultChanges []roleAssignmentDefaultChange,
) authtypes.AuthActionResponse {
	s.auditAssignmentMutation(ctx, updated, event, previous, defaultChanges)
	publishRoleAssignmentInvalidation(ctx, updated, map[string]struct{}{})
	s.revokeAssignmentHolderTokens(ctx, updated)
	return assignmentMutationResponse(updated)
}

// AssignUserRoles applies a company assignment set in one database transaction.
func (s *Service) AssignUserRoles(
	ctx context.Context,
	req authtypes.AssignUserRolesRequest,
) (authtypes.AuthActionResponse, error) {
	if len(req.Assignments) == 0 {
		return authtypes.AuthActionResponse{}, apperr.Validation("assignments are required")
	}
	if len(req.Assignments) > maxBulkRoleAssignments {
		return authtypes.AuthActionResponse{}, apperr.Validation("assignments cannot exceed 100 items")
	}

	mutations := make([]roleAssignmentMutation, 0, len(req.Assignments))
	resolvedScopes := make([]tenant.ResolvedScope, 0, len(req.Assignments))
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		mutations, resolvedScopes = mutations[:0], resolvedScopes[:0]
		for _, assignment := range req.Assignments {
			prepared, prepareErr := s.prepareUserRoleAssignment(txCtx, assignment)
			if prepareErr != nil {
				return prepareErr
			}
			mutation, mutateErr := s.assignPreparedRoleInTx(txCtx, prepared)
			if mutateErr != nil {
				return mutateErr
			}
			if err := s.carryTillRole(txCtx, mutation.previous, mutation.assignment); err != nil {
				return err
			}
			if err := s.ensureAssigneeEmployee(txCtx, mutation.assignment); err != nil {
				return err
			}
			mutations = append(mutations, mutation)
			resolvedScopes = append(resolvedScopes, prepared.resolved)
		}
		for i := range mutations {
			queryCtx := tenant.WithScope(txCtx, resolvedScopes[i].Scope)
			canonical, getErr := s.crud.Get(queryCtx, "UserRole", conv.AsString(mutations[i].assignment["id"]))
			if getErr != nil {
				return getErr
			}
			mutations[i].assignment = canonical
		}
		return nil
	})
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	items := make([]map[string]any, 0, len(mutations))
	invalidatedTenants := make(map[string]struct{}, len(mutations))
	for _, mutation := range mutations {
		s.auditAssignmentMutation(
			ctx,
			mutation.assignment,
			"user_role.assigned",
			mutation.previous,
			mutation.defaultChanges,
		)
		publishRoleAssignmentInvalidation(ctx, mutation.assignment, invalidatedTenants)
		s.revokeAssignmentHolderTokens(ctx, mutation.assignment)
		items = append(items, assignmentResponse(mutation.assignment))
	}
	return authtypes.AuthActionResponse{Success: true, Data: map[string]any{"items": items}}, nil
}

// UpdateUserRoleAssignment changes one of a person's assignments: its role,
// the branches it covers, or when it applies. Their other roles stay.
func (s *Service) UpdateUserRoleAssignment(
	ctx context.Context,
	req authtypes.UpdateUserRoleAssignmentRequest,
) (authtypes.AuthActionResponse, error) {
	assignmentID, err := requireAssignmentID(req.AssignmentID)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	if req.RoleType == nil && req.RoleID == nil && req.IsActive == nil && req.IsDefault == nil && req.Status == nil && req.ApprovalNote == nil &&
		req.ValidFrom == nil && req.ExpiresAt == nil && req.WarehouseIDs == nil {
		return authtypes.AuthActionResponse{}, apperr.Validation("at least one assignment field is required")
	}

	resolved, err := verifyManagedAssignmentAccess(ctx)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	updated, previous, defaultChanges, err := s.mutateRoleAssignment(ctx, resolved, assignmentID, req)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	return s.finishAssignmentMutation(ctx, updated, previous, "user_role.updated", defaultChanges), nil
}

// RevokeUserRole soft-revokes an assignment so the audit trail remains intact.
func (s *Service) RevokeUserRole(
	ctx context.Context,
	req authtypes.RevokeUserRoleRequest,
) (authtypes.AuthActionResponse, error) {
	assignmentID, err := requireAssignmentID(req.AssignmentID)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	resolved, err := verifyManagedAssignmentAccess(ctx)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	status := "revoked"
	inactive := false
	updated, previous, defaultChanges, err := s.mutateRoleAssignment(ctx, resolved, assignmentID, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: assignmentID,
		IsActive:     &inactive,
		Status:       &status,
	})
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	return s.finishAssignmentMutation(ctx, updated, previous, "user_role.revoked", defaultChanges), nil
}

// RevokeUserRoles soft-revokes an explicit assignment set in one transaction.
func (s *Service) RevokeUserRoles(
	ctx context.Context,
	req authtypes.RevokeUserRolesRequest,
) (authtypes.AuthActionResponse, error) {
	ids, err := normalizeRoleAssignmentIDs(req.AssignmentIDs)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}
	resolved, err := verifyManagedAssignmentAccess(ctx)
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}

	items := make([]map[string]any, len(ids))
	mutations := make([]roleAssignmentMutation, 0, len(ids))
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows := make([]map[string]any, len(ids))
		for i, id := range ids {
			found, _, listErr := s.crud.ListForUpdate(
				txCtx,
				"UserRole",
				map[string]any{"id": id},
				1,
				0,
			)
			if listErr != nil {
				return listErr
			}
			if len(found) != 1 || conv.AsString(found[0]["id"]) != id {
				return apperr.NotFound("user role assignment", id)
			}
			if scopeErr := validateManagedAssignmentScope(resolved, found[0]); scopeErr != nil {
				return scopeErr
			}
			rows[i] = found[0]
		}

		status := "revoked"
		inactive := false
		for i, row := range rows {
			if userRoleRevocationComplete(row) {
				items[i] = assignmentResponse(row)
				continue
			}
			updated, previous, defaultChanges, mutateErr := s.mutateRoleAssignment(
				txCtx,
				resolved,
				ids[i],
				authtypes.UpdateUserRoleAssignmentRequest{
					AssignmentID: ids[i],
					IsActive:     &inactive,
					Status:       &status,
				},
			)
			if mutateErr != nil {
				return mutateErr
			}
			items[i] = assignmentResponse(updated)
			mutations = append(mutations, roleAssignmentMutation{
				assignment: updated, previous: previous, defaultChanges: defaultChanges,
			})
		}
		return nil
	})
	if err != nil {
		return authtypes.AuthActionResponse{}, err
	}

	invalidatedTenants := make(map[string]struct{}, len(mutations))
	for _, mutation := range mutations {
		s.auditAssignmentMutation(ctx, mutation.assignment, "user_role.revoked", mutation.previous, mutation.defaultChanges)
		publishRoleAssignmentInvalidation(ctx, mutation.assignment, invalidatedTenants)
		s.revokeAssignmentHolderTokens(ctx, mutation.assignment)
	}
	return authtypes.AuthActionResponse{Success: true, Data: map[string]any{
		"items": items,
		"count": len(mutations),
	}}, nil
}

func (s *Service) mutateRoleAssignment(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	assignmentID string,
	req authtypes.UpdateUserRoleAssignmentRequest,
) (map[string]any, map[string]any, []roleAssignmentDefaultChange, error) {

	var updated, previous map[string]any
	var defaultChanges []roleAssignmentDefaultChange
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		defaultChanges = nil
		repo := s.crud
		rows, _, listErr := repo.ListForUpdate(txCtx, "UserRole", map[string]any{"id": assignmentID}, 1, 0)
		if listErr != nil {
			return listErr
		}
		if len(rows) == 0 || conv.AsString(rows[0]["id"]) != assignmentID {
			return apperr.NotFound("user role assignment", assignmentID)
		}
		row := rows[0]
		if scopeErr := validateManagedAssignmentScope(resolved, row); scopeErr != nil {
			return scopeErr
		}
		txCtx = rowpolicy.WithGovernedMutation(txCtx, "UserRole")

		// A caller limited to some branches leaves roles that reach further alone.
		if limitErr := refuseWiderBranches(txCtx, rowBranches(row)); limitErr != nil {
			return limitErr
		}
		callerRole := access.GrantingRole(ctx)
		previousRoleType := assignmentRoleType(row)
		roleType := previousRoleType
		roleID := strings.TrimSpace(conv.AsString(row["role_id"]))
		roleChanged := false
		if req.RoleType != nil {
			if strings.TrimSpace(*req.RoleType) == "" {
				return apperr.Validation("role_type is required")
			}
			roleType = normalizeRoleType(*req.RoleType)
			roleChanged = roleType != previousRoleType
			if platformauth.AssignmentLevel(roleType) >= 999 || roleType == "platform_admin" {
				return authtypes.ErrCannotAssignRole
			}
			if roleChanged && req.RoleID == nil {
				roleID = ""
			}
		}
		if req.RoleID != nil {
			roleID = strings.TrimSpace(*req.RoleID)
			roleChanged = roleChanged || roleID != strings.TrimSpace(conv.AsString(row["role_id"]))
		}
		rowTenantID := strings.TrimSpace(conv.AsString(row["tenant_id"]))
		rowCompanyID := strings.TrimSpace(conv.AsString(row["company_id"]))
		if roleChanged {
			if !rolelevel.CanAssign(callerRole, previousRoleType) || !rolelevel.CanAssign(callerRole, roleType) {
				return authtypes.ErrCannotAssignRole
			}
			role, validateErr := s.assignableRole(txCtx, roleID, roleType, rowTenantID, rowCompanyID)
			if validateErr != nil {
				return validateErr
			}
			if takenErr := s.refuseRoleHeldTwice(txCtx, row, role); takenErr != nil {
				return takenErr
			}
		}
		branches := rowBranches(row)
		if req.WarehouseIDs != nil {
			var branchErr error
			if branches, branchErr = s.assignableBranches(txCtx, *req.WarehouseIDs, roleType, rowTenantID, rowCompanyID); branchErr != nil {
				return branchErr
			}
		}
		// Changing a role changes what its branches give away, so both are
		// judged together.
		if roleChanged || req.WarehouseIDs != nil {
			if missing := s.refuseMissingBranches(txCtx, roleID, branches); missing != nil {
				return missing
			}
			if limitErr := refuseWiderBranches(txCtx, branches); limitErr != nil {
				return limitErr
			}
		}
		wasEffective := userRoleAssignmentActiveAt(row, time.Now().UTC())
		metadata, metaErr := normalizeAssignmentUpdate(row, req, time.Now().UTC())
		if metaErr != nil {
			return metaErr
		}
		if metadata.isActive || roleChanged {
			if ownErr := refuseOwnRoles(txCtx, conv.AsString(row["member_id"])); ownErr != nil {
				return ownErr
			}
		}
		// Turning a role back on gives it again, so it is judged as when it was
		// first given: the role may since have been deleted, or grant more than
		// this caller may give.
		switchedOn := metadata.isActive && metadata.status == "active" && !wasEffective &&
			(!userRoleAdministrativelyActive(row) || req.ValidFrom != nil || req.ExpiresAt != nil)
		if switchedOn && !roleChanged {
			if _, giveErr := s.assignableRole(txCtx, roleID, roleType, rowTenantID, rowCompanyID); giveErr != nil {
				return giveErr
			}
		}
		willBeEffective := assignmentMetadataEffective(metadata, time.Now().UTC())
		if metadata.isDefault != nil && *metadata.isDefault && !willBeEffective {
			if req.IsDefault != nil && *req.IsDefault {
				return apperr.Validation("default assignment must be currently effective")
			}
			clearDefault := false
			metadata.isDefault = &clearDefault
		}
		if roleChanged || (metadata.isActive && metadata.status == "active") {
			if tenantWideAssignmentRole(roleType) && rowCompanyID != "" {
				return apperr.Validation("tenant administrator roles must be tenant scoped")
			}
			if !tenantWideAssignmentRole(roleType) && rowCompanyID == "" {
				return apperr.Validation("company role must be company scoped")
			}
		}
		if !metadata.isActive && conv.ToBool(row["is_default"]) {
			clearDefault := false
			metadata.isDefault = &clearDefault
		}
		if req.IsDefault != nil && *req.IsDefault && !canChangeAssignmentDefaults(resolved) {
			return apperr.Forbidden("tenant administrator access is required to change the default role")
		}
		// A scheduled or lapsed grant is still one a higher rank made: changing
		// it needs the same rank as changing one in effect.
		requiresHierarchy := userRoleAdministrativelyActive(row) || willBeEffective || roleChanged || (req.IsDefault != nil && *req.IsDefault) ||
			req.ValidFrom != nil || req.ExpiresAt != nil || req.WarehouseIDs != nil || (metadata.isActive && metadata.status == "active")
		if requiresHierarchy && !rolelevel.CanAssign(callerRole, roleType) &&
			!tenant.IsPlatformAdminRole(resolved.Role) {
			return authtypes.ErrCannotAssignRole
		}

		if wasEffective && tenantWideAssignmentRole(previousRoleType) {
			requiredUntil, hasExpiry := assignmentTime(metadata.expiresAt)
			if !willBeEffective || !tenantWideAssignmentRole(roleType) || hasExpiry {
				if protectErr := ensureTenantAdminContinuity(
					txCtx,
					repo,
					assignmentID,
					conv.AsString(row["tenant_id"]),
					requiredUntil,
				); protectErr != nil {
					return protectErr
				}
			}
		}

		if metadata.isDefault != nil && *metadata.isDefault {
			changes, clearErr := clearOtherDefaultAssignments(txCtx, repo, row)
			if clearErr != nil {
				return clearErr
			}
			defaultChanges = append(defaultChanges, changes...)
		}

		previous = cloneAssignment(row)
		updates := assignmentMetadataPayload(metadata)
		if roleChanged {
			setAssignmentRole(updates, roleType, roleID)
		}
		if req.WarehouseIDs != nil {
			updates["warehouse_ids"] = branches
		}
		if metaErr = entitlements.AdmitPeople(txCtx, rowTenantID, func() error {
			var updateErr error
			updated, updateErr = repo.Update(txCtx, "UserRole", assignmentID, updates)
			return updateErr
		}); metaErr != nil {
			return metaErr
		}
		changes, defaultErr := s.ensureActiveDefaultAssignment(txCtx, repo, updated, resolved)
		if defaultErr != nil {
			return defaultErr
		}
		defaultChanges = append(defaultChanges, changes...)
		if updated, metaErr = repo.Get(txCtx, "UserRole", assignmentID); metaErr != nil {
			return metaErr
		}
		if err := announceRole(txCtx, previous, updated); err != nil {
			return err
		}
		return s.carryTillRole(txCtx, previous, updated)
	})
	return updated, previous, defaultChanges, err
}
