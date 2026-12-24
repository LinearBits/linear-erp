// Package authztest provides a real-RBAC-backed plugincaps.AuthorizationPort
// and registry helpers for module unit tests. It lives outside internal/testutil
// so platform/authcore's own test files — which import internal/testutil for
// mocks — do not form an import cycle through this package's dependency on
// platform/authcore.
package authztest

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// realAuthorizationPort adapts platform/authcore's context-scoped RBAC
// resolution to plugincaps.AuthorizationPort. It exists so module unit tests
// can exercise real allow/deny decisions when constructing handlers/services
// that now take an injected AuthorizationPort instead of calling authcore
// package-level functions directly, without each test package having to
// redeclare the same adapter.
type realAuthorizationPort struct{}

func (realAuthorizationPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if err := platformauth.CheckPermission(ctx, req.Resource, platformauth.Action(req.Action)); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (realAuthorizationPort) CheckPermission(ctx context.Context, resource, action string) error {
	return platformauth.CheckPermission(ctx, resource, platformauth.Action(action))
}

func (realAuthorizationPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	limits, err := platformauth.CheckPermissionWithLimits(ctx, resource, platformauth.Action(action))
	if err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return limits.PluginLimits(), nil
}

func (realAuthorizationPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (realAuthorizationPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return platformauth.PassesDataScope(ctx, entity, item)
}

func (realAuthorizationPort) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	return platformauth.StripUnpermittedFields(ctx, entity, data, platformauth.Action(action))
}

func (realAuthorizationPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return platformauth.StripReadRestrictedFields(ctx, entity, item)
}

func (realAuthorizationPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.ApplyDataScopeToFilters(ctx, entity, filters)
}

func (realAuthorizationPort) BranchLimit(ctx context.Context, resource, action string) ([]string, bool) {
	return platformauth.BranchLimit(ctx, resource, platformauth.NormalizeAction(action))
}

func (realAuthorizationPort) RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.RoleRecordFilters(ctx, entity, filters)
}

func (realAuthorizationPort) DataScopeType(ctx context.Context, resource string) string {
	return platformauth.DataScopeType(ctx, resource)
}

func (realAuthorizationPort) AuthorityRole(ctx context.Context, resource string, actions ...string) string {
	typed := make([]platformauth.Action, len(actions))
	for i, a := range actions {
		typed[i] = platformauth.Action(a)
	}
	return platformauth.AuthorityRole(ctx, resource, typed...)
}

func (realAuthorizationPort) VisibleCustomFields(ctx context.Context, fields customfields.Fields) customfields.Fields {
	return platformauth.VisibleCustomFields(ctx, fields)
}

func (realAuthorizationPort) PublishRBACPolicyInvalidation(ctx context.Context, roleID string) {
	platformauth.PublishRBACPolicyInvalidation(ctx, roleID)
}

func (realAuthorizationPort) AreaBeyondCreator(ctx context.Context, permissions [][2]string) string {
	return platformauth.AreaBeyondCreator(ctx, permissions)
}

// RealAuthorizationPort returns a plugincaps.AuthorizationPort backed by
// platform/authcore's real RBAC/ABAC resolution, for tests that need
// authentic allow/deny decisions (e.g. a "cashier denied, admin allowed"
// case) rather than a blanket permissive stub.
func RealAuthorizationPort() plugincaps.AuthorizationPort {
	return realAuthorizationPort{}
}
