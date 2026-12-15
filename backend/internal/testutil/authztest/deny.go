package authztest

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// DenyAll is an AuthorizationPort that refuses everything: Authorize denies,
// the permission checks return plugincaps.ErrCapabilityUnavailable, no record
// passes the data scope and every field is stripped. Embed it to allow only
// the calls a test exercises.
type DenyAll struct{}

func (DenyAll) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: false, Reason: "denied by authztest.DenyAll"}
}

func (DenyAll) CheckPermission(context.Context, string, string) error {
	return plugincaps.ErrCapabilityUnavailable
}

func (DenyAll) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, plugincaps.ErrCapabilityUnavailable
}

func (DenyAll) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}

func (DenyAll) PassesDataScope(context.Context, string, map[string]any) bool { return false }

func (DenyAll) StripUnpermittedFields(context.Context, string, map[string]any, string) map[string]any {
	return map[string]any{}
}

func (DenyAll) StripReadRestrictedFields(context.Context, string, map[string]any) map[string]any {
	return map[string]any{}
}

func (DenyAll) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

var _ plugincaps.AuthorizationPort = DenyAll{}
