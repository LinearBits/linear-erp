package rbac

import (
	"context"
	"fmt"
	"slices"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const (
	fieldHidden   = "hidden"
	fieldReadOnly = "read_only"
)

// applyRoleRules returns the rules a role has after a request: the ones it
// names, over the ones already stored.
func applyRoleRules(stored platformauth.RoleRules, req authtypes.CustomRoleRules) (platformauth.RoleRules, error) {
	rules := stored
	if req.DataScope != nil {
		rules.Scope, rules.OwnRecords = req.DataScope.Type, req.DataScope.Records
	}
	if req.FieldRules != nil {
		rules.Fields = nil
		for _, rule := range *req.FieldRules {
			access := strings.ToLower(strings.TrimSpace(rule.Access))
			if access != fieldHidden && access != fieldReadOnly {
				return rules, apperr.Validation("choose whether the field is hidden or read only").
					WithDetails(map[string]any{"field": "field_rules"})
			}
			rules.Fields = append(rules.Fields, platformauth.RoleFieldRule{
				Resource: rule.Resource, Field: rule.Field, ReadOnly: access == fieldReadOnly,
			})
		}
	}
	if req.Restrictions != nil {
		rules.Never = nil
		for _, rule := range *req.Restrictions {
			rules.Never = append(rules.Never, platformauth.RoleActionRule{Resource: rule.Resource, Action: rule.Action})
		}
	}
	return platformauth.NormalizeRoleRules(rules)
}

// describeRoleRules is the response form of a role's rules.
func describeRoleRules(rules platformauth.RoleRules) authtypes.CustomRoleRules {
	fields := make([]authtypes.RoleFieldRule, 0, len(rules.Fields))
	for _, rule := range rules.Fields {
		access := fieldHidden
		if rule.ReadOnly {
			access = fieldReadOnly
		}
		fields = append(fields, authtypes.RoleFieldRule{Resource: rule.Resource, Field: rule.Field, Access: access})
	}
	never := make([]authtypes.RoleRestriction, 0, len(rules.Never))
	for _, rule := range rules.Never {
		never = append(never, authtypes.RoleRestriction{Resource: rule.Resource, Action: rule.Action})
	}
	return authtypes.CustomRoleRules{
		DataScope:  &authtypes.RoleDataScope{Type: rules.Scope, Records: rules.OwnRecords},
		FieldRules: &fields, Restrictions: &never,
	}
}

// rolePermissions answers what a role with these permissions over a built-in
// one allows: its own word on an action, else the built-in role's.
func rolePermissions(baseRoleType string, permissions []authtypes.CustomRolePermissionEntry) func(string, platformauth.Action) bool {
	own := make(map[string]bool, len(permissions))
	for _, p := range canonicalRolePermissions(permissions) {
		own[p.Resource+":"+p.Action] = p.Granted
	}
	return func(resource string, action platformauth.Action) bool {
		resource = platformauth.NormalizeResource(resource)
		if granted, named := own[resource+":"+string(action)]; named {
			return granted
		}
		return platformauth.HasPermission(baseRoleType, resource, action)
	}
}

// builtInRoleTypes are the roles a company gives its people, most able first.
var builtInRoleTypes = []string{
	"company_admin", "manager", "supervisor", "accountant", "inventory_manager",
	"cashier", "sales_rep", "inventory_staff", "employee", "viewer",
}

// ListBuiltInRoles returns the roles every company has and what each allows.
// They are read from the policy the server enforces, not from stored rows.
func (s *Service) ListBuiltInRoles(ctx context.Context) ([]authtypes.BuiltInRole, error) {
	if err := platformauth.CheckPermission(ctx, "role", platformauth.ActionView); err != nil {
		return nil, err
	}
	out := make([]authtypes.BuiltInRole, 0, len(builtInRoleTypes))
	for _, role := range builtInRoleTypes {
		out = append(out, authtypes.BuiltInRole{RoleType: role, Permissions: builtInPermissions(ctx, role)})
	}
	return out, nil
}

// builtInPermissions lists what a built-in role allows, by record type.
func builtInPermissions(ctx context.Context, role string) map[string][]string {
	out := map[string][]string{}
	for resource, row := range platformauth.ListEffectivePermissions(ctx, role, "", "") {
		if actions := platformauth.GrantedActions(row); len(actions) > 0 {
			slices.Sort(actions)
			out[resource] = actions
		}
	}
	return out
}

// refuseHoldersWithoutBranch keeps a role from being set to chosen branches
// while people hold it with none chosen: they would lose every record at once.
func (s *Service) refuseHoldersWithoutBranch(ctx context.Context, roleID string) error {
	assignments, err := scanCRUDRows(ctx, s.crud, "UserRole", map[string]any{"role_id": roleID})
	if err != nil {
		return fmt.Errorf("list role assignments: %w", err)
	}
	without := 0
	for _, row := range assignments {
		if !userRoleRevocationComplete(row) && len(conv.AsStringList(row["warehouse_ids"])) == 0 {
			without++
		}
	}
	if without == 0 {
		return nil
	}
	return apperr.Conflict(fmt.Sprintf("Choose the branches of the people who hold this role first (%d without one).", without)).
		WithDetails(map[string]any{"field": "data_scope", "reason": "no_branch", "count": without})
}
