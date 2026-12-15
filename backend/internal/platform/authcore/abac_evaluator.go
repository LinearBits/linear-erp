package authcore

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// rolePolicyABACEvaluator applies roles.restrictions JSON after RBAC grants access.
// Empty or missing restrictions are permissive (no additional deny); a policy
// that cannot be loaded or has an unrecognised shape denies.
type rolePolicyABACEvaluator struct{}

// NewRolePolicyABACEvaluator returns an ABACEvaluator backed by RolePolicyLoader.
func NewRolePolicyABACEvaluator() ABACEvaluator {
	return &rolePolicyABACEvaluator{}
}

func (e *rolePolicyABACEvaluator) EvaluateRestrictions(
	ctx context.Context,
	roleID, resource string,
	action Action,
) bool {
	loader := getRolePolicyLoader()
	if loader == nil {
		return true
	}
	scope := tenant.FromContext(ctx)
	roleType := scope.Role
	if roleType == "" {
		roleType = roleFromContext(ctx)
	}
	policy, err := loader.LoadRolePolicy(ctx, roleID, roleType, scope.TenantID)
	if err != nil {
		return false
	}
	if policy == nil || len(policy.Restrictions) == 0 {
		return true
	}
	return !isActionDeniedByRestrictions(policy.Restrictions, resource, action)
}

// isActionDeniedByRestrictions interprets a restrictions object shaped like:
//
//	{"deny": {"product": ["delete"], "*": ["admin"]}}
//
// Any other shape denies every action, so a mistyped restriction never
// silently grants access.
func isActionDeniedByRestrictions(restrictions map[string]any, resource string, action Action) bool {
	if len(restrictions) == 0 {
		return false
	}
	if len(restrictions) != 1 {
		return true
	}
	denyRoot, ok := restrictions["deny"].(map[string]any)
	if !ok {
		return true
	}
	canonResource := NormalizeResource(resource)
	actionStr := string(NormalizeAction(string(action)))
	for resKey, rawActions := range denyRoot {
		actions, ok := restrictionActions(rawActions)
		if !ok {
			return true
		}
		if !restrictionResourceMatches(resKey, canonResource) {
			continue
		}
		for _, act := range actions {
			if act == "*" || act == actionStr {
				return true
			}
		}
	}
	return false
}

func restrictionResourceMatches(key, canonicalResource string) bool {
	key = NormalizeResource(key)
	if key == "*" {
		return true
	}
	return key == canonicalResource
}

// restrictionActions reads a deny entry: one action or a list of actions.
// ok is false for any other value.
func restrictionActions(raw any) (actions []string, ok bool) {
	var items []any
	switch v := raw.(type) {
	case string:
		items = []any{v}
	case []any:
		items = v
	default:
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, isString := item.(string)
		if !isString {
			return nil, false
		}
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out = append(out, s)
		}
	}
	return out, true
}
