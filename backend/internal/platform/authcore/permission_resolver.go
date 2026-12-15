package authcore

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// PermissionResolution holds the outcome of a unified permission check.
type PermissionResolution struct {
	Allowed bool
	Limits  RoleLimits
	Role    string
}

type permissionSubject struct {
	role         string
	roleID       string
	baseRoleType string
	apiKeyScopes []string
}

func permissionSubjectFromContext(ctx context.Context) permissionSubject {
	role := roleFromContext(ctx)
	sub := permissionSubject{
		role:         role,
		roleID:       roleIDFromContext(ctx),
		baseRoleType: baseRoleFromContext(ctx),
		apiKeyScopes: apiKeyScopesFromContext(ctx),
	}
	if sub.baseRoleType == "" {
		sub.baseRoleType = sub.role
	}
	return sub
}

// ResolvePermission is the single authorization brain for system roles, custom
// roles, and API key scopes. Callers enforce company scope separately when needed.
func ResolvePermission(
	ctx context.Context,
	subject permissionSubject,
	resource string,
	action Action,
) (PermissionResolution, error) {
	res := PermissionResolution{Role: subject.role, Limits: GetRoleLimits(subject.baseRoleType)}
	canonAction := NormalizeAction(string(action))
	canonResource := resolveResource(resource)

	if subject.role == "" {
		return res, apperr.Unauthorized("unauthenticated: no role in context")
	}

	if subject.role == "api_key" {
		res.Allowed = CheckAPIScopePermission(subject.apiKeyScopes, canonResource, canonAction)
		if !res.Allowed {
			return res, apperr.Forbidden("insufficient API key scope for " + string(canonAction) + " on " + canonResource)
		}
		return res, nil
	}

	if subject.roleID != "" {
		if loader := getCustomRoleLoader(); loader != nil {
			allowed, err := loader.HasCustomPermission(
				ctx, subject.roleID, subject.baseRoleType, canonResource, canonAction,
			)
			if err != nil {
				logging.LogInfraFailure(ctx, "auth.permission.custom_role_check_failed", "auth.ResolvePermission", "has_custom_permission", err)
				return res, apperr.Forbidden("insufficient permissions for " + string(canonAction) + " on " + canonResource)
			}
			if allowed {
				// GAP-188: apply ABAC restrictions after the RBAC grant succeeds.
				if abac := getABACEvaluator(); abac != nil {
					if !abac.EvaluateRestrictions(ctx, subject.roleID, canonResource, canonAction) {
						return res, apperr.Forbidden("ABAC restriction denied " + string(canonAction) + " on " + canonResource)
					}
				}
				res.Allowed = true
				return res, nil
			}
			return res, apperr.Forbidden("insufficient permissions for " + string(canonAction) + " on " + canonResource)
		}
	}

	res.Allowed = HasPermission(subject.role, resource, canonAction)
	if !res.Allowed {
		return res, apperr.Forbidden("insufficient permissions for " + string(canonAction) + " on " + canonResource)
	}
	// GAP-188: apply ABAC restrictions for system roles that pass the RBAC check.
	// ABAC is invoked AFTER RBAC to further restrict (never to expand) access.
	if abac := getABACEvaluator(); abac != nil {
		if !abac.EvaluateRestrictions(ctx, subject.roleID, canonResource, canonAction) {
			res.Allowed = false
			return res, apperr.Forbidden("ABAC restriction denied " + string(canonAction) + " on " + canonResource)
		}
	}
	return res, nil
}

// ListEffectivePermissions returns resource→action grants for bootstrap/UI.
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

	out["platform_admin"] = map[string]bool{"view": false, "admin": false}
	return out
}
