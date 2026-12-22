package rbac

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// assignedRole is the role an assignment gives.
type assignedRole struct {
	roleType string
	roleID   string
	name     string
	// custom is false for a built-in role, named by its type whether or not
	// the assignment also carries the built-in role's id.
	custom bool
	// inBranches is true for a role over chosen branches: an assignment of it
	// names them.
	inBranches bool
}

// requireBranches refuses an assignment of a role over chosen branches that
// names none: the person would see nothing.
func (r assignedRole) requireBranches(branches []string) error {
	if r.inBranches && len(branches) == 0 {
		return apperr.Validation("choose at least one branch for this role").
			WithDetails(map[string]any{"field": "warehouse_ids"})
	}
	return nil
}

// refuseMissingBranches is requireBranches for a stored assignment of roleID.
func (s *Service) refuseMissingBranches(ctx context.Context, roleID string, branches []string) error {
	if roleID == "" || len(branches) > 0 {
		return nil
	}
	role, err := s.crud.Get(ctx, "Role", roleID)
	if err != nil {
		return roleLookupError(roleID, err)
	}
	inBranches, err := overChosenBranches(role)
	if err != nil {
		return err
	}
	return assignedRole{inBranches: inBranches}.requireBranches(branches)
}

func overChosenBranches(role map[string]any) (bool, error) {
	rules, err := platformauth.RoleRulesOf(role)
	if err != nil {
		return false, apperr.Internal("read role rules", err)
	}
	return rules.Scope == platformauth.DataScopeLocations, nil
}

// assignableRole checks that roleID (empty for a built-in role named by
// roleType) is a role of the workspace the caller may give in companyID.
func (s *Service) assignableRole(ctx context.Context, roleID, roleType, tenantID, companyID string) (assignedRole, error) {
	none := assignedRole{}
	if roleID == "" {
		return assignedRole{roleType: roleType}, nil
	}
	role, err := s.crud.Get(ctx, "Role", roleID)
	if err != nil || role == nil {
		return none, apperr.NotFound("role", roleID)
	}
	if active, exists := role["is_active"]; exists && !conv.ToBool(active) {
		return none, apperr.NotFound("role", roleID)
	}
	if conv.ToBool(role["archived"]) {
		return none, apperr.NotFound("role", roleID)
	}
	if deletedAt, exists := role["deleted_at"]; exists && deletedAt != nil && strings.TrimSpace(conv.AsString(deletedAt)) != "" {
		return none, apperr.NotFound("role", roleID)
	}

	roleTenantID := strings.TrimSpace(conv.AsString(role["tenant_id"]))
	isGlobalSystemRole := roleTenantID == "" && conv.ToBool(role["is_system_role"])
	if roleTenantID != tenantID && !isGlobalSystemRole {
		return none, apperr.NotFound("role", roleID)
	}
	roleCompanyID := strings.TrimSpace(conv.AsString(role["company_id"]))
	if roleCompanyID != "" && roleCompanyID != companyID {
		return none, apperr.NotFound("role", roleID)
	}

	baseRoleType := strings.TrimSpace(conv.AsString(role["base_role_type"]))
	if baseRoleType == "" {
		baseRoleType = strings.TrimSpace(conv.AsString(role["role_code"]))
	}
	if baseRoleType == "" || normalizeRoleType(baseRoleType) != roleType {
		return none, apperr.Validation("role_id does not match role_type")
	}
	if err := s.validateAssignerHoldsRoleGrants(ctx, role); err != nil {
		return none, err
	}
	inBranches, err := overChosenBranches(role)
	if err != nil {
		return none, err
	}
	return assignedRole{
		roleType: roleType, roleID: roleID, name: strings.TrimSpace(conv.AsString(role["name"])),
		custom: !builtInRole(role), inBranches: inBranches,
	}, nil
}

func builtInRole(role map[string]any) bool {
	return conv.ToBool(role["is_system_role"]) || conv.ToBool(role["is_system"])
}

// givesRole reports whether an assignment already gives role: the same custom
// role, or the same built-in role by name.
func (s *Service) givesRole(ctx context.Context, row map[string]any, role assignedRole) (bool, error) {
	if assignmentRoleType(row) != role.roleType {
		return false, nil
	}
	held := strings.TrimSpace(conv.AsString(row["role_id"]))
	if held == role.roleID {
		return true, nil
	}
	if role.custom {
		return false, nil
	}
	if held == "" {
		return true, nil
	}
	stored, err := s.crud.Get(ctx, "Role", held)
	if apperr.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Wrap("load the role of an assignment", err)
	}
	return builtInRole(stored), nil
}

// refuseRoleHeldTwice refuses to turn an assignment into a role the person has
// from another active assignment in the same company.
func (s *Service) refuseRoleHeldTwice(ctx context.Context, row map[string]any, role assignedRole) error {
	tenantID, companyID := strings.TrimSpace(conv.AsString(row["tenant_id"])), strings.TrimSpace(conv.AsString(row["company_id"]))
	rows, _, err := s.crud.ListForUpdate(ctx, "UserRole", map[string]any{
		"auth_user_id": conv.AsString(row["auth_user_id"]), "tenant_id": tenantID,
	}, maxRoleAssignmentRows, 0)
	if err != nil {
		return err
	}
	for _, other := range assignmentRowsForScope(rows, tenantID, companyID) {
		if conv.AsString(other["id"]) == conv.AsString(row["id"]) || !userRoleAdministrativelyActive(other) {
			continue
		}
		same, err := s.givesRole(ctx, other, role)
		if err != nil {
			return err
		}
		if same {
			return errRoleHeld()
		}
	}
	return nil
}

func errRoleHeld() error {
	return apperr.Conflict("this person already has this role in this company").
		WithDetails(map[string]any{"field": "role_id", "reason": "duplicate"})
}

func rowBranches(row map[string]any) []string { return conv.AsStringList(row["warehouse_ids"]) }

// assignableBranches checks that the branches a role is to be limited to are
// open branches of the company; none means every branch.
func (s *Service) assignableBranches(ctx context.Context, requested []string, roleType, tenantID, companyID string) ([]string, error) {
	branches := make([]string, 0, len(requested))
	for _, raw := range requested {
		if id := strings.TrimSpace(raw); id != "" && !slices.Contains(branches, id) {
			branches = append(branches, id)
		}
	}
	if len(branches) == 0 {
		return branches, nil
	}
	if companyID == "" || tenant.IsTenantAdminRole(roleType) {
		return nil, apperr.Validation("a role for the whole workspace cannot be limited to branches").
			WithDetails(map[string]any{"field": "warehouse_ids"})
	}
	if len(branches) > maxRoleBranches {
		return nil, apperr.Validation("a role can be limited to at most 50 branches; leave them empty to cover every branch").
			WithDetails(map[string]any{"field": "warehouse_ids"})
	}
	rows, _, err := plugincaps.NewCRUDInventoryLookup(s.crud).ListWarehouses(ctx, map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "id": map[string]any{"$in": branches},
	}, maxRoleBranches, 0)
	if err != nil {
		return nil, apperr.Wrap("look up the branches of a role", err)
	}
	for _, id := range branches {
		if !slices.ContainsFunc(rows, func(row map[string]any) bool {
			return conv.AsString(row["id"]) == id && strings.TrimSpace(conv.AsString(row["company_id"])) == companyID && !conv.ToBool(row["archived"])
		}) {
			return nil, apperr.Validation("choose branches of this company").
				WithDetails(map[string]any{"field": "warehouse_ids", "id": id})
		}
	}
	return branches, nil
}

const maxRoleBranches = 50

// refuseOwnRoles stops anybody but an administrator, who has every permission
// already, from giving themselves a role or changing one they hold: roles add
// up, so one below their own rank can still allow what theirs does not.
func refuseOwnRoles(ctx context.Context, userID string) error {
	scope := tenant.FromContext(ctx)
	if self := strings.TrimSpace(scope.UserID); self == "" || self != strings.TrimSpace(userID) {
		return nil
	}
	if tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) ||
		(strings.EqualFold(scope.Role, "company_admin") && scope.RoleID == "") {
		return nil
	}
	return apperr.Forbidden("you cannot change your own roles; ask another administrator")
}

// refuseWiderBranches stops a caller whose own access is limited to some
// branches from giving, changing or taking away a role that reaches further.
func refuseWiderBranches(ctx context.Context, branches []string) error {
	own, limited := callerBranches(ctx)
	if !limited {
		return nil
	}
	if len(branches) > 0 && !slices.ContainsFunc(branches, func(id string) bool { return !slices.Contains(own, id) }) {
		return nil
	}
	return apperr.Forbidden("your own role covers only some branches; you can manage roles for those branches only").
		WithDetails(map[string]any{"field": "warehouse_ids", "reason": "outside_your_branches"})
}

// callerBranches are the branches of the role that lets the caller manage
// other people's access; limited is false when it covers the whole company.
func callerBranches(ctx context.Context) (branches []string, limited bool) {
	gate := plugincaps.GateFrom(ctx)
	if gate.Resource == "" {
		gate = plugincaps.Gate{Resource: "accesscontrol", Action: string(platformauth.ActionManage)}
	}
	return platformauth.BranchLimit(ctx, gate.Resource, platformauth.Action(gate.Action))
}
