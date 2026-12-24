package authcore

import (
	"context"
	"slices"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// APIKeyArea aliases plugincaps.APIKeyArea so packages outside authcore share
// one catalog definition.
type APIKeyArea = plugincaps.APIKeyArea

// APIKeyAreas lists what a key can be given one by one.
func APIKeyAreas() []APIKeyArea { return plugincaps.APIKeyAreas() }

// APIKeyAreaOf finds an area by its resource.
func APIKeyAreaOf(resource string) (APIKeyArea, bool) { return plugincaps.APIKeyAreaOf(resource) }

// keyReads reports whether the caller is an API key given resource on its own.
// It then reads all of them: its creator could (AreaBeyondCreator).
func keyReads(ctx context.Context, scope tenant.Scope, resource string) bool {
	return scope.Role == "api_key" && slices.Contains(apiKeyScopesFromContext(ctx), "read:"+resource)
}

// AreaBeyondCreator says why a key the caller makes may not have an area's
// permissions on its own, "" when it may. A key has no role to hold it to a
// branch, to the caller's own records or away from a field, so it is given only
// to somebody who is held to nothing.
func AreaBeyondCreator(ctx context.Context, permissions [][2]string) string {
	scope := tenant.FromContext(ctx)
	writes := false
	for _, p := range permissions {
		resource, action := p[0], p[1]
		writes = writes || action != string(ActionView)
		rule := callerRowRule(plugincaps.WithRecordAction(ctx, action), scope, scopedEntityFor(resource))
		_, limited := BranchLimit(ctx, resource, NormalizeAction(action))
		if (!rule.every && !rule.company) || limited || plugincaps.PartOfCompany(DataScopeType(ctx, resource)) {
			return "your role covers only some of these records, and a key would cover all of them"
		}
	}
	if len(HiddenFields(ctx)) > 0 {
		return "your role hides some details from you, and a key would show them"
	}
	if writes && len(ReadOnlyFields(ctx)) > 0 {
		return "there are details your role does not let you change, and a key would change them"
	}
	return ""
}

func apiKeyAreaPermissions() map[string]map[Action]bool {
	areas := plugincaps.APIKeyAreas()
	out := make(map[string]map[Action]bool, len(areas))
	for _, a := range areas {
		for _, p := range slices.Concat(a.Permissions(false), a.Permissions(true)) {
			if out[p[0]] == nil {
				out[p[0]] = map[Action]bool{}
			}
			out[p[0]][Action(p[1])] = true
		}
	}
	return out
}
