package authcore

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EffectivePermissions are the grants of every role the scope's caller holds
// in its company, added up.
func EffectivePermissions(ctx context.Context, scope tenant.Scope) map[string]map[string]bool {
	grants := scope.Grants()
	if len(grants) < 2 {
		return ListEffectivePermissions(ctx, scope.Role, scope.RoleID, scope.BaseRoleType)
	}
	maps := make([]map[string]map[string]bool, len(grants))
	for i, g := range grants {
		maps[i] = ListEffectivePermissions(ctx, g.Role, g.RoleID, g.BaseRoleType)
	}
	return AddPermissions(ctx, grants, maps)
}

// AddPermissions is what one person's roles grant together, given what each
// grants on its own: an action one of them grants and none of them never
// allows (forbiddenByARole).
func AddPermissions(ctx context.Context, grants []tenant.RoleGrant, maps []map[string]map[string]bool) map[string]map[string]bool {
	out := addUp(maps)
	if len(grants) > 1 && !heldByAdministrator(grants) {
		for _, g := range grants {
			denyRestricted(ctx, out, g.RoleID, g.Role)
		}
	}
	return out
}

// addUp merges permission maps. A row for a resource replaces the
// wildcard row for it, so each role's own answer is worked out before the
// roles are added up: one role's narrow row for a resource must not hide the
// wildcard grant of another.
func addUp(maps []map[string]map[string]bool) map[string]map[string]bool {
	resources := map[string]bool{}
	actions := map[string]bool{"*": true}
	for _, m := range maps {
		for resource, row := range m {
			resources[resource] = true
			for action := range row {
				actions[action] = true
			}
		}
	}
	out := make(map[string]map[string]bool, len(resources))
	for resource := range resources {
		merged := map[string]bool{}
		for _, m := range maps {
			row, named := m[resource]
			if !named {
				row = m["*"]
			}
			for action := range actions {
				if rowAllows(row, action) {
					merged[action] = true
				}
			}
		}
		if merged["*"] {
			// The wildcard covers every action: name the ones no role allows.
			for action := range actions {
				if !merged[action] {
					merged[action] = false
				}
			}
		}
		out[resource] = merged
	}
	return out
}

// GrantedActions lists what a permission row grants. A wildcard that some
// action is taken out of is spelled out, since a list of grants cannot carry
// the exception.
func GrantedActions(row map[string]bool) []string {
	denied := false
	for _, allowed := range row {
		denied = denied || !allowed
	}
	var out []string
	if denied && (row["*"] || row[string(ActionAdmin)]) {
		for _, action := range knownActions {
			if rowAllows(row, string(action)) {
				out = append(out, string(action))
			}
		}
		return out
	}
	for action, allowed := range row {
		if allowed {
			out = append(out, action)
		}
	}
	return out
}

// PermissionsAllow reads one permission out of a map EffectivePermissions made.
func PermissionsAllow(permissions map[string]map[string]bool, resource string, action Action) bool {
	row, named := permissions[NormalizeResource(resource)]
	if !named {
		row = permissions["*"]
	}
	return rowAllows(row, string(action))
}

func rowAllows(row map[string]bool, action string) bool {
	if allowed, named := row[action]; named {
		return allowed
	}
	return row["*"] || row[string(ActionAdmin)]
}

// denyRestricted takes what the role's restrictions deny out of its grants, so
// a screen offers only what the server will accept. A policy that cannot be
// read or is malformed denies everything, as the permission check does.
func denyRestricted(ctx context.Context, out map[string]map[string]bool, roleID, role string) {
	loader := getRolePolicyLoader()
	if loader == nil || getABACEvaluator() == nil {
		return
	}
	policy, err := loader.LoadRolePolicy(ctx, roleID, role, tenant.FromContext(ctx).TenantID)
	if err != nil {
		clear(out)
		return
	}
	if policy == nil || len(policy.Restrictions) == 0 {
		return
	}
	for resource := range out {
		if resource != "*" {
			denyRow(policy.Restrictions, resource, out[resource])
		}
	}
	deny, _ := policy.Restrictions["deny"].(map[string]any)
	for key := range deny {
		resource := NormalizeResource(key)
		if _, named := out[resource]; named || resource == "*" {
			continue
		}
		row := map[string]bool{}
		for action, granted := range out["*"] {
			row[action] = granted
		}
		denyRow(policy.Restrictions, resource, row)
		out[resource] = row
	}
	if star := out["*"]; star != nil {
		denyRow(policy.Restrictions, "*", star)
	}
}

// knownActions are the actions a wildcard grant stands for when a restriction
// takes one of them away.
var knownActions = []Action{
	ActionView, ActionCreate, ActionEdit, ActionDelete, ActionExport, ActionImport, ActionAdmin, ActionArchive,
	ActionRestore, ActionVoid, ActionApprove, ActionConfigure, ActionManage, ActionAssign, ActionAccess,
	ActionPublish, ActionReceive,
}

func denyRow(restrictions map[string]any, resource string, row map[string]bool) {
	if row[string(ActionAdmin)] {
		row["*"] = true
	}
	for _, action := range knownActions {
		if isActionDeniedByRestrictions(restrictions, resource, action) {
			row[string(action)] = false
		}
	}
	for action := range row {
		if isActionDeniedByRestrictions(restrictions, resource, Action(action)) {
			row[action] = false
		}
	}
}

// ListEffectivePermissions returns one role's resource→action grants, less what
// its restrictions deny, for bootstrap/UI. EffectivePermissions is the same for
// a caller with all their roles.
func ListEffectivePermissions(
	ctx context.Context,
	role, roleID, baseRoleType string,
) map[string]map[string]bool {
	subject := permissionSubject{role: role, roleID: roleID, baseRoleType: baseRoleType}
	if subject.baseRoleType == "" {
		subject.baseRoleType = role
	}
	out := make(map[string]map[string]bool)

	if strings.EqualFold(role, "platform_admin") {
		out["*"] = map[string]bool{"*": true}
		return out
	}

	roleRegistryMu.RLock()
	roleDef, ok := roleRegistry[strings.ToLower(role)]
	roleRegistryMu.RUnlock()

	if !ok && baseRoleType != "" {
		roleRegistryMu.RLock()
		roleDef, ok = roleRegistry[strings.ToLower(baseRoleType)]
		roleRegistryMu.RUnlock()
	}

	if ok {
		for res, acts := range roleDef.Permissions {
			row := out[res]
			if row == nil {
				row = make(map[string]bool)
				out[res] = row
			}
			for act, granted := range acts {
				if granted {
					row[string(act)] = true
				}
			}
		}
	}

	if roleID != "" {
		if loader := getCustomRoleLoader(); loader != nil {
			perms, err := loader.LoadCustomRolePermissions(ctx, roleID)
			if err != nil {
				logging.LogInfraFailure(ctx, "auth.permission.list_custom_role_failed", "auth.ListEffectivePermissions", "load_custom_role_permissions", err)
			}
			if err != nil {
				return map[string]map[string]bool{}
			}
			if err == nil {
				for res, acts := range perms {
					row := out[res]
					if row == nil {
						row = make(map[string]bool)
						for action, granted := range out["*"] {
							row[action] = granted
						}
						out[res] = row
					}
					for act, granted := range acts {
						row[string(act)] = granted
					}
				}
			}
		} else {
			return map[string]map[string]bool{}
		}
	}

	denyRestricted(ctx, out, roleID, role)
	out["platform_admin"] = map[string]bool{"view": false, "admin": false}
	return out
}
