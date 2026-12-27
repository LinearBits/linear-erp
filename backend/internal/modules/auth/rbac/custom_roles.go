package rbac

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CreateCustomRole creates a custom role and inserts its permissions into role_permissions.
func (s *Service) CreateCustomRole(
	ctx context.Context,
	req authtypes.CreateCustomRoleRequest,
) (*authtypes.CustomRoleResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if err := platformauth.CheckPermission(ctx, "role", platformauth.ActionCreate); err != nil {
		return nil, err
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, apperr.Validation("role name is required")
	}
	// Stored in the canonical form every reader compares against.
	req.BaseRoleType = strings.ToLower(strings.TrimSpace(req.BaseRoleType))
	if req.BaseRoleType == "" {
		return nil, apperr.Validation("base_role_type is required")
	}
	if err := validateCustomRoleHierarchy(platformauth.AuthorityRole(ctx, "role", platformauth.ActionCreate), req.BaseRoleType); err != nil {
		return nil, err
	}
	if strings.TrimSpace(resolved.TenantID) == "" {
		return nil, apperr.Validation("tenant context required for custom role")
	}
	if err := validateDelegatedPermissions(ctx, req.Permissions); err != nil {
		return nil, err
	}
	rules, err := applyRoleRules(platformauth.RoleRules{}, req.CustomRoleRules)
	if err != nil {
		return nil, err
	}
	if err := platformauth.RefuseWiderRules(ctx, rules, rolePermissions(req.BaseRoleType, req.Permissions)); err != nil {
		return nil, err
	}
	ruleColumns, err := rules.Columns()
	if err != nil {
		return nil, fmt.Errorf("encode role rules: %w", err)
	}

	roleID := uuid.New().String()
	now := time.Now()

	doCreate := func(ctx context.Context) error {
		repo := s.crud
		// Two roles of one name cannot be told apart in a role picker; a
		// built-in role's name is taken too. (The unique index
		// uq_roles_custom_name backs this for a rename.)
		if err := s.refuseTakenRoleName(ctx, resolved.TenantID, resolved.CompanyID, req.Name); err != nil {
			return err
		}
		roleData := map[string]any{
			"id":             roleID,
			"tenant_id":      resolved.TenantID,
			"company_id":     resolved.CompanyID,
			"name":           req.Name,
			"description":    req.Description,
			"base_role_type": req.BaseRoleType,
			"is_system_role": false,
			"is_active":      true,
			"created_at":     now,
			"updated_at":     now,
		}
		for column, value := range ruleColumns {
			if value != nil {
				roleData[column] = value
			}
		}
		created, err := repo.Create(ctx, "Role", roleData)
		if err != nil {
			return fmt.Errorf("create custom role: %w", err)
		}

		for _, perm := range canonicalRolePermissions(req.Permissions) {
			permData := map[string]any{
				"id":         uuid.New().String(),
				"role_id":    roleID,
				"tenant_id":  resolved.TenantID,
				"resource":   perm.Resource,
				"action":     perm.Action,
				"granted":    perm.Granted,
				"created_at": now,
			}
			if _, err := repo.Create(ctx, "RolePermission", permData); err != nil {
				return fmt.Errorf("create role permission: %w", err)
			}
		}
		return crud.PublishCreated(tenant.WithRowScope(ctx, created), "Role", roleID, created)
	}

	if err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return doCreate(txCtx)
	}); err != nil {
		return nil, err
	}

	s.auditCustomRole(ctx, roleID, "role_created", map[string]any{
		"name":             req.Name,
		"description":      req.Description,
		"base_role_type":   req.BaseRoleType,
		"permission_count": len(req.Permissions),
		"rules":            describeRoleRules(rules),
	})

	platformauth.PublishRBACPolicyInvalidation(ctx, roleID)

	return &authtypes.CustomRoleResponse{
		RoleID:       roleID,
		Name:         req.Name,
		Description:  req.Description,
		BaseRoleType: req.BaseRoleType,
		Permissions:  req.Permissions,

		CustomRoleRules: describeRoleRules(rules),
	}, nil
}

// roleNameKey is the form two role names are compared in.
func roleNameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// refuseTakenRoleName refuses a name another role the company can pick
// already has: one of its own roles, a role of the whole workspace, or a
// built-in role.
func (s *Service) refuseTakenRoleName(ctx context.Context, tenantID, companyID, name string) error {
	want := roleNameKey(name)
	for _, filters := range []map[string]any{
		{"tenant_id": tenantID},
		{"is_system_role": true},
	} {
		rows, err := s.crud.ListData(tenant.BypassContext(ctx), "Role", filters, maxRoleNameRows, 0)
		if err != nil {
			return fmt.Errorf("list roles for the name check: %w", err)
		}
		for _, row := range rows {
			if roleNameKey(conv.AsString(row["name"])) != want {
				continue
			}
			rowTenant, rowCompany := strings.TrimSpace(conv.AsString(row["tenant_id"])), strings.TrimSpace(conv.AsString(row["company_id"]))
			system, _ := row["is_system_role"].(bool)
			if system || (rowTenant == tenantID && (rowCompany == "" || rowCompany == strings.TrimSpace(companyID))) {
				return apperr.Conflict(fmt.Sprintf("a role named %q already exists; choose another name", name)).
					WithDetails(map[string]any{"field": "name", "reason": "duplicate"})
			}
		}
	}
	return nil
}

// maxRoleNameRows bounds the name check; a workspace has a few dozen roles.
const maxRoleNameRows = 1000

// canonicalRolePermissions maps each entry to its canonical resource/action and
// keeps one row per pair (role_permissions is unique on it): aliases such as two
// resource names for one catalog key, or the permission matrix sending a whole
// category, would otherwise collide. A grant on any duplicate wins.
func canonicalRolePermissions(perms []authtypes.CustomRolePermissionEntry) []authtypes.CustomRolePermissionEntry {
	out := make([]authtypes.CustomRolePermissionEntry, 0, len(perms))
	seen := make(map[string]int, len(perms))
	for _, perm := range perms {
		entry := authtypes.CustomRolePermissionEntry{
			Resource: platformauth.NormalizeResource(perm.Resource),
			Action:   string(platformauth.NormalizeAction(perm.Action)),
			Granted:  perm.Granted,
		}
		key := entry.Resource + ":" + entry.Action
		if i, ok := seen[key]; ok {
			out[i].Granted = out[i].Granted || entry.Granted
			continue
		}
		seen[key] = len(out)
		out = append(out, entry)
	}
	return out
}

// UpdateCustomRolePermissions replaces all permissions for a custom role.
func (s *Service) UpdateCustomRolePermissions(
	ctx context.Context,
	req authtypes.UpdateCustomRolePermissionsRequest,
) (*authtypes.CustomRoleResponse, error) {
	if err := platformauth.CheckPermission(ctx, "role", platformauth.ActionEdit); err != nil {
		return nil, err
	}
	if req.RoleID == "" {
		return nil, apperr.Validation("role_id is required")
	}

	repo := s.crud

	role, err := repo.Get(ctx, "Role", req.RoleID)
	if err != nil {
		return nil, roleLookupError(req.RoleID, err)
	}

	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, fmt.Errorf("resolve tenant scope for permissions: %w", err)
	}
	if err := assertCustomRoleInScope(role, resolved); err != nil {
		return nil, err
	}
	if err := validateCustomRoleHierarchy(platformauth.AuthorityRole(ctx, "role", platformauth.ActionEdit), conv.AsString(role["base_role_type"])); err != nil {
		return nil, err
	}
	if err := validateDelegatedPermissions(ctx, req.Permissions); err != nil {
		return nil, err
	}
	stored, err := platformauth.RoleRulesOf(role)
	if err != nil {
		return nil, fmt.Errorf("read role rules: %w", err)
	}
	rules, err := applyRoleRules(stored, req.CustomRoleRules)
	if err != nil {
		return nil, err
	}
	if err := platformauth.RefuseWiderRules(ctx, rules, rolePermissions(conv.AsString(role["base_role_type"]), req.Permissions)); err != nil {
		return nil, err
	}
	ruleColumns, err := rules.Columns()
	if err != nil {
		return nil, fmt.Errorf("encode role rules: %w", err)
	}
	needsBranches := rules.Scope == platformauth.DataScopeLocations && stored.Scope != platformauth.DataScopeLocations

	// Wrap delete-then-insert in a transaction so a partial failure cannot leave
	// the role with empty or incomplete permissions (security-relevant invariant).
	doUpdate := func(txCtx context.Context) error {
		locked, err := entityplugin.LockRow(txCtx, repo, "Role", req.RoleID)
		if err != nil {
			return err
		}
		if saved := crud.ToTimePtr(locked["updated_at"]); req.UpdatedAt != nil && saved != nil &&
			!saved.Truncate(time.Microsecond).Equal(req.UpdatedAt.Truncate(time.Microsecond)) {
			return apperr.PreconditionFailed("this role was changed by someone else; reload it and apply your changes again")
		}
		if needsBranches {
			if err := s.refuseHoldersWithoutBranch(txCtx, req.RoleID); err != nil {
				return err
			}
		}
		updated, err := repo.Update(txCtx, "Role", req.RoleID, ruleColumns)
		if err != nil {
			return fmt.Errorf("save role rules: %w", err)
		}
		existingPerms, err := listRolePermissionsPaged(txCtx, repo, req.RoleID)
		if err != nil {
			return fmt.Errorf("list existing permissions: %w", err)
		}
		for _, p := range existingPerms {
			if id, ok := p["id"].(string); ok {
				if _, err := repo.Delete(txCtx, "RolePermission", id); err != nil {
					return fmt.Errorf("delete permission: %w", err)
				}
			}
		}

		now := time.Now()
		for _, perm := range canonicalRolePermissions(req.Permissions) {
			permData := map[string]any{
				"id":         uuid.New().String(),
				"role_id":    req.RoleID,
				"tenant_id":  resolved.TenantID,
				"resource":   perm.Resource,
				"action":     perm.Action,
				"granted":    perm.Granted,
				"created_at": now,
			}
			if _, err := repo.Create(txCtx, "RolePermission", permData); err != nil {
				return fmt.Errorf("create role permission: %w", err)
			}
		}
		return crud.PublishUpdated(tenant.WithRowScope(txCtx, updated), "Role", req.RoleID, locked, updated)
	}

	if err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return doUpdate(txCtx)
	}); err != nil {
		return nil, err
	}

	s.auditCustomRole(ctx, req.RoleID, "role.permissions_updated", map[string]any{
		"permission_count": len(req.Permissions),
		"rules_before":     describeRoleRules(stored),
		"rules":            describeRoleRules(rules),
	})

	platformauth.PublishCustomRoleInvalidation(ctx, req.RoleID)

	name, _ := role["name"].(string)
	desc, _ := role["description"].(string)
	base, _ := role["base_role_type"].(string)

	return &authtypes.CustomRoleResponse{
		RoleID:       req.RoleID,
		Name:         name,
		Description:  desc,
		BaseRoleType: base,
		Permissions:  req.Permissions,

		CustomRoleRules: describeRoleRules(rules),
	}, nil
}

// GetCustomRolePermissions returns a custom role with its expanded permissions.
func (s *Service) GetCustomRolePermissions(ctx context.Context, roleID string) (*authtypes.CustomRoleResponse, error) {
	if err := platformauth.CheckPermission(ctx, "role", platformauth.ActionView); err != nil {
		return nil, err
	}

	repo := s.crud
	role, err := repo.Get(ctx, "Role", roleID)
	if err != nil {
		return nil, roleLookupError(roleID, err)
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if err := assertCustomRoleInScope(role, resolved); err != nil {
		return nil, err
	}

	perms, err := listRolePermissionsPaged(ctx, repo, roleID)
	if err != nil {
		return nil, fmt.Errorf("list role permissions: %w", err)
	}

	entries := make([]authtypes.CustomRolePermissionEntry, 0, len(perms))
	for _, p := range perms {
		resource, _ := p["resource"].(string)
		action, _ := p["action"].(string)
		granted, _ := p["granted"].(bool)
		entries = append(entries, authtypes.CustomRolePermissionEntry{
			Resource: resource,
			Action:   action,
			Granted:  granted,
		})
	}

	name, _ := role["name"].(string)
	desc, _ := role["description"].(string)
	base, _ := role["base_role_type"].(string)
	rules, err := platformauth.RoleRulesOf(role)
	if err != nil {
		return nil, fmt.Errorf("read role rules: %w", err)
	}

	return &authtypes.CustomRoleResponse{
		RoleID:       roleID,
		Name:         name,
		Description:  desc,
		BaseRoleType: base,
		Permissions:  entries,

		BasePermissions: builtInPermissions(ctx, base),
		UpdatedAt:       crud.ToTimePtr(role["updated_at"]),
		CustomRoleRules: describeRoleRules(rules),
	}, nil
}

// DeleteCustomRole deletes a custom role's permissions and archives the role.
func (s *Service) DeleteCustomRole(ctx context.Context, roleID string) error {
	if err := platformauth.CheckPermission(ctx, "role", platformauth.ActionDelete); err != nil {
		return err
	}

	repo := s.crud

	role, err := repo.Get(ctx, "Role", roleID)
	if err != nil {
		return roleLookupError(roleID, err)
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	if err := assertCustomRoleInScope(role, resolved); err != nil {
		return err
	}
	if err := validateCustomRoleHierarchy(platformauth.AuthorityRole(ctx, "role", platformauth.ActionDelete), conv.AsString(role["base_role_type"])); err != nil {
		return err
	}

	// The lock waits for a request that is giving the role. READ COMMITTED, so
	// the list after it has the person that request gave it to.
	if err := db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		if _, err := entityplugin.LockRow(txCtx, repo, "Role", roleID); err != nil {
			return err
		}
		// Deleting the grants under a user who still holds the role would
		// silently leave them the base role's permissions.
		assignments, err := scanCRUDRows(txCtx, repo, "UserRole", map[string]any{"role_id": roleID})
		if err != nil {
			return fmt.Errorf("list role assignments for delete: %w", err)
		}
		for _, assignment := range assignments {
			if !userRoleRevocationComplete(assignment) {
				return apperr.Conflict("role is still assigned to users; revoke or change those assignments first")
			}
		}
		perms, err := listRolePermissionsPaged(txCtx, repo, roleID)
		if err != nil {
			return fmt.Errorf("list permissions for delete: %w", err)
		}
		for _, p := range perms {
			if id, ok := p["id"].(string); ok {
				if _, err := repo.Delete(txCtx, "RolePermission", id); err != nil {
					return fmt.Errorf("delete role permission %s: %w", id, err)
				}
			}
		}
		// A role is archive-only: the entity repository refuses to delete one.
		if _, err := repo.Archive(txCtx, "Role", roleID, "deleted"); err != nil {
			return fmt.Errorf("archive role: %w", err)
		}
		return crud.PublishDeleted(tenant.WithRowScope(txCtx, role), "Role", roleID, role)
	}); err != nil {
		return err
	}

	s.auditCustomRole(ctx, roleID, "role_deleted", nil)

	platformauth.PublishCustomRoleInvalidation(ctx, roleID)

	return nil
}

func listRolePermissionsPaged(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	roleID string,
) ([]map[string]any, error) {
	return scanCRUDRows(ctx, repo, "RolePermission", map[string]any{"role_id": roleID})
}

func scanCRUDRows(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	entity string,
	filters map[string]any,
) ([]map[string]any, error) {
	filters = pagination.SkipTotal(filters)
	return pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := repo.List(ctx, entity, filters, limit, offset)
		return page, err
	})
}

func (s *Service) auditCustomRole(ctx context.Context, roleID, action string, payload map[string]any) {
	if roleID == "" {
		return
	}
	s.audit.Write(ctx, "Role", roleID, action, payload)
}

// roleLookupError is 404 for a missing role and the lookup's own error
// (a database failure stays a 500) otherwise.
func roleLookupError(roleID string, err error) error {
	if apperr.IsNotFound(err) {
		return apperr.NotFound("role", roleID)
	}
	return apperr.Wrap("load role", err)
}
