package authcore

import (
	"context"
	"slices"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PermissionResolution holds the outcome of a unified permission check.
type PermissionResolution struct {
	Allowed bool
	// Limits are the most generous among the roles that allow the action.
	Limits RoleLimits
	Role   string
	// Grants are the roles that allow the action, strongest first.
	Grants []tenant.RoleGrant
}

// permissionSubject is who a check is for: one role (role, roleID,
// baseRoleType) and any further roles held beside it.
type permissionSubject struct {
	role         string
	roleID       string
	baseRoleType string
	apiKeyScopes []string
	warehouseIDs []string
	others       []tenant.RoleGrant
	companyID    string
	person       []tenant.RoleGrant // see tenant.HeldRoles
}

func permissionSubjectFromContext(ctx context.Context) permissionSubject {
	role := roleFromContext(ctx)
	scope := tenant.FromContext(ctx)
	sub := permissionSubject{
		role:         role,
		roleID:       roleIDFromContext(ctx),
		baseRoleType: baseRoleFromContext(ctx),
		apiKeyScopes: apiKeyScopesFromContext(ctx),
		warehouseIDs: scope.MainGrant().WarehouseIDs,
		others:       scope.OtherGrants(),
		companyID:    scope.CompanyID,
	}
	if scope.Held != nil {
		sub.person = scope.Held.Person
	}
	// The other roles come from where the main one does: a token's roles are
	// never combined with those of a different caller's scope.
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil && claims.Role != "" {
		sub.warehouseIDs, sub.others, sub.person = claims.WarehouseIDs, claims.OtherRoles, claims.Person
		if sub.companyID == "" {
			sub.companyID = claims.CompanyID
		}
	}
	if sub.baseRoleType == "" {
		sub.baseRoleType = sub.role
	}
	return sub
}

func subjectFromGrant(g tenant.RoleGrant) permissionSubject {
	return permissionSubject{role: strings.TrimSpace(g.Role), roleID: g.RoleID, baseRoleType: g.Base()}
}

func (s permissionSubject) grants() []tenant.RoleGrant {
	main := tenant.RoleGrant{Role: s.role, RoleID: s.roleID, BaseRoleType: s.baseRoleType, WarehouseIDs: s.warehouseIDs}
	return tenant.GrantsIn(main, s.others, s.companyID)
}

// ResolvePermission is the single authorization brain for system roles, custom
// roles, and API key scopes. A person with several roles may do what any one
// of them allows and none of them forbids: each is judged alone with its own
// overrides, and what one never allows (its restrictions) no other role gives
// back. Callers enforce company scope separately when needed.
func ResolvePermission(
	ctx context.Context,
	subject permissionSubject,
	resource string,
	action Action,
) (PermissionResolution, error) {
	grants := subject.grants()
	if len(grants) < 2 {
		res, err := resolveRolePermission(ctx, subject, resource, action)
		if err != nil {
			return res, err
		}
		if len(subject.person) > 0 && forbiddenByARole(ctx, subject.person, resolveResource(resource), NormalizeAction(string(action))) {
			res.Allowed = false
			return res, apperr.Forbidden("ABAC restriction denied " + string(action) + " on " + resource)
		}
		res.Grants = grants
		return res, nil
	}
	res := PermissionResolution{Role: subject.role, Limits: GetRoleLimits(subject.baseRoleType)}
	var limits []RoleLimits
	for _, g := range grants {
		one, err := resolveRolePermission(ctx, subjectFromGrant(g), resource, action)
		if err != nil || !one.Allowed {
			continue
		}
		res.Grants = append(res.Grants, g)
		limits = append(limits, one.Limits)
	}
	canonResource, canonAction := resolveResource(resource), NormalizeAction(string(action))
	if len(res.Grants) == 0 {
		return res, apperr.Forbidden("insufficient permissions for " + string(canonAction) + " on " + canonResource)
	}
	if forbiddenByARole(ctx, grants, canonResource, canonAction) || forbiddenByARole(ctx, subject.person, canonResource, canonAction) {
		res.Grants = nil
		return res, apperr.Forbidden("ABAC restriction denied " + string(canonAction) + " on " + canonResource)
	}
	res.Allowed = true
	res.Limits = mergeRoleLimits(limits)
	for _, g := range res.Grants {
		if base := g.Base(); !slices.Contains(res.Limits.Roles, base) {
			res.Limits.Roles = append(res.Limits.Roles, base)
		}
	}
	return res, nil
}

// forbiddenByARole reports whether one of a person's roles never allows the
// action. A workspace administrator is held to no such rule, as with the
// record and field rules (scope_branches.go, scope_fields.go): else another
// role could lock the owner out of taking it away.
func forbiddenByARole(ctx context.Context, grants []tenant.RoleGrant, resource string, action Action) bool {
	abac := getABACEvaluator()
	if abac == nil || heldByAdministrator(grants) {
		return false
	}
	return slices.ContainsFunc(grants, func(g tenant.RoleGrant) bool {
		return !abac.EvaluateRestrictions(ctx, g.RoleID, strings.TrimSpace(g.Role), resource, action)
	})
}

func heldByAdministrator(grants []tenant.RoleGrant) bool {
	return slices.ContainsFunc(grants, func(g tenant.RoleGrant) bool { return tenant.IsTenantAdminRole(g.Role) })
}

// resolveRolePermission judges one role on its own.
func resolveRolePermission(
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
					if !abac.EvaluateRestrictions(ctx, subject.roleID, subject.role, canonResource, canonAction) {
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
		if !abac.EvaluateRestrictions(ctx, subject.roleID, subject.role, canonResource, canonAction) {
			res.Allowed = false
			return res, apperr.Forbidden("ABAC restriction denied " + string(canonAction) + " on " + canonResource)
		}
	}
	return res, nil
}

// AuthorityRole is the built-in role whose rank bounds an action that grants,
// changes or removes another person's access: the strongest of the caller's
// roles that itself allows action on resource. Without it a person could
// borrow the rank of one role for a permission only a weaker one gives them.
// Empty when no role allows the action.
func AuthorityRole(ctx context.Context, resource string, actions ...Action) string {
	subject := permissionSubjectFromContext(ctx)
	if len(subject.grants()) < 2 {
		return rankedRole(tenant.RoleGrant{Role: subject.role, BaseRoleType: subject.baseRoleType})
	}
	best, bestLevel := "", 1000
	for _, action := range actions {
		res, err := ResolvePermission(ctx, subject, resource, action)
		if err != nil {
			continue
		}
		for _, g := range res.Grants {
			role := rankedRole(g)
			if level := ResolverLevel(role); level < bestLevel {
				best, bestLevel = role, level
			}
		}
	}
	return best
}

// rankedRole is the name a grant ranks by: its role, or the built-in role
// behind it when the role itself has no rank.
func rankedRole(g tenant.RoleGrant) string {
	if role := strings.TrimSpace(g.Role); ResolverLevel(role) < 999 {
		return role
	}
	return g.Base()
}
