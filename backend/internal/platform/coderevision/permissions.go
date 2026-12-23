package coderevision

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const revisionResource = "config_revision"

// authcoreAuthorizationPort adapts platform/authcore's package-level
// CheckPermission to plugincaps.AuthorizationPort. It is the single default
// implementation coderevision uses when nothing is injected via
// Store.WithAuthz / Handler.WithAuthz (current production constructors rely on
// this default), so this is the only place in the package allowed to import
// platform/authcore directly. GetPermissions and CheckPermissionWithLimits are
// unused by coderevision and return zero values.
type authcoreAuthorizationPort struct{}

func (authcoreAuthorizationPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if err := platformauth.CheckPermission(ctx, req.Resource, platformauth.Action(req.Action)); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (authcoreAuthorizationPort) CheckPermission(ctx context.Context, resource, action string) error {
	return platformauth.CheckPermission(ctx, resource, platformauth.Action(action))
}

func (authcoreAuthorizationPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, platformauth.CheckPermission(ctx, resource, platformauth.Action(action))
}

func (authcoreAuthorizationPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (authcoreAuthorizationPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return platformauth.PassesDataScope(ctx, entity, item)
}

func (authcoreAuthorizationPort) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	return platformauth.StripUnpermittedFields(ctx, entity, data, platformauth.Action(action))
}

func (authcoreAuthorizationPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return platformauth.StripReadRestrictedFields(ctx, entity, item)
}

func (authcoreAuthorizationPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.ApplyDataScopeToFilters(ctx, entity, filters)
}

var defaultAuthorizationPort plugincaps.AuthorizationPort = authcoreAuthorizationPort{}

func checkSubmitPermission(ctx context.Context, authz plugincaps.AuthorizationPort) error {
	if err := authz.CheckPermission(ctx, revisionResource, plugincaps.ActionPublish); err == nil {
		return nil
	}
	return authz.CheckPermission(ctx, "workflowlogic", plugincaps.ActionPublish)
}

func checkApprovePermission(ctx context.Context, authz plugincaps.AuthorizationPort) error {
	if err := authz.CheckPermission(ctx, revisionResource, plugincaps.ActionApprove); err == nil {
		return nil
	}
	return authz.CheckPermission(ctx, "workflowlogic", plugincaps.ActionApprove)
}

func checkViewPermission(ctx context.Context, authz plugincaps.AuthorizationPort) error {
	if err := authz.CheckPermission(ctx, revisionResource, plugincaps.ActionView); err == nil {
		return nil
	}
	return authz.CheckPermission(ctx, "workflowlogic", plugincaps.ActionView)
}
