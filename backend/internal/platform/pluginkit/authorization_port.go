package pluginkit

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func logAuthorizationResolveFailure(ctx context.Context, location string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, "authorization_proxy.resolve_failed",
		logging.ErrorAttr(err),
		slog.String("capability", string(AuthorizationCapability)),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, "resolve"),
	)
}

// noRecordID is a filter value no record carries: a data-scope filter that
// cannot be computed matches nothing.
const noRecordID = "00000000-0000-0000-0000-000000000000"

// authorizationProxy resolves CapAuthorization on every call. Methods that
// cannot return an error fail closed when the resolve fails: nothing is
// allowed, in scope, writable or readable.
type authorizationProxy struct {
	registry ServiceRegistry
}

// AuthorizationFromRegistry returns an AuthorizationPort that resolves
// CapAuthorization through registry on every call.
func AuthorizationFromRegistry(registry ServiceRegistry) plugincaps.AuthorizationPort {
	return &authorizationProxy{registry: registry}
}

func (p *authorizationProxy) resolve(ctx context.Context) (plugincaps.AuthorizationPort, error) {
	return ResolveCapability(ctx, p.registry, AuthorizationCapability)
}

func (p *authorizationProxy) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.Authorize")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return port.Authorize(ctx, req)
}

func (p *authorizationProxy) CheckPermission(ctx context.Context, resource, action string) error {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.CheckPermission")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.CheckPermission(ctx, resource, action)
}

func (p *authorizationProxy) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.CheckPermissionWithLimits")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return port.CheckPermissionWithLimits(ctx, resource, action)
}

func (p *authorizationProxy) GetPermissions(ctx context.Context, userID, tenantID string) ([]string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.GetPermissions")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetPermissions(ctx, userID, tenantID)
}

// EffectivePermissionsForRole implements plugincaps.RolePermissionResolver by
// delegating to the resolved port when it supports the extension; otherwise it
// returns an empty (fail-closed) map.
func (p *authorizationProxy) EffectivePermissionsForRole(ctx context.Context, role, roleID, baseRoleType string) map[string]map[string]bool {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.EffectivePermissionsForRole")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.EffectivePermissionsForRole", err)
		return map[string]map[string]bool{}
	}
	if resolver, ok := port.(plugincaps.RolePermissionResolver); ok {
		return resolver.EffectivePermissionsForRole(ctx, role, roleID, baseRoleType)
	}
	return map[string]map[string]bool{}
}

// RoleLimitsForUser implements plugincaps.UserRoleLimitsResolver by
// delegating to the resolved port; a port without the extension fails closed.
func (p *authorizationProxy) RoleLimitsForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.RoleLimitsForUser")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return plugincaps.RoleLimitsForUser(ctx, port, req)
}

// ContextForUser implements plugincaps.UserContextResolver by delegating to
// the resolved port; a port without the extension fails closed.
func (p *authorizationProxy) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.ContextForUser")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return plugincaps.ContextForUser(ctx, port, req)
}

// PermissionHolders implements plugincaps.CompanyPermissionHolders the same way.
func (p *authorizationProxy) PermissionHolders(ctx context.Context, req plugincaps.AuthorizeRequest) ([]plugincaps.PermissionHolder, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return plugincaps.PermissionHolders(ctx, port, req)
}

// CountCompanyApprovers implements plugincaps.CompanyApproverCounter by
// delegating to the resolved port; a port without the extension fails closed.
func (p *authorizationProxy) CountCompanyApprovers(ctx context.Context, req plugincaps.AuthorizeRequest, limit int) (int, error) {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.CountCompanyApprovers")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		return 0, err
	}
	return plugincaps.CountCompanyApprovers(ctx, port, req, limit)
}

// DataScopeType implements plugincaps.DataScopeTypeResolver by delegating to
// the resolved port; a port without the extension reports "".
func (p *authorizationProxy) DataScopeType(ctx context.Context, resource string) string {
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.DataScopeType", err)
		// Neither "" nor the whole company: SeesPartOfCompany refuses it.
		return "unresolved"
	}
	return plugincaps.DataScopeType(ctx, port, resource)
}

// BranchLimit and RoleRecordFilters implement plugincaps.RoleRecordScope by
// delegating to the resolved port. When it cannot be resolved the caller
// reaches no branch.
func (p *authorizationProxy) BranchLimit(ctx context.Context, resource, action string) ([]string, bool) {
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.BranchLimit", err)
		return nil, true
	}
	return plugincaps.StrictBranchLimit(ctx, port, resource, action)
}

func (p *authorizationProxy) RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.RoleRecordFilters", err)
		return map[string]any{"id": "-none-"}
	}
	return plugincaps.RoleRecordFilters(ctx, port, entity, filters)
}

func (p *authorizationProxy) AuthorityRole(ctx context.Context, resource string, actions ...string) string {
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.AuthorityRole", err)
		return ""
	}
	return plugincaps.AuthorityRole(ctx, port, resource, actions...)
}

func (p *authorizationProxy) VisibleCustomFields(ctx context.Context, fields customfields.Fields) customfields.Fields {
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.VisibleCustomFields", err)
		return customfields.Fields{}
	}
	return plugincaps.VisibleCustomFields(ctx, port, fields)
}

func (p *authorizationProxy) PublishRBACPolicyInvalidation(ctx context.Context, roleID string) {
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.PublishRBACPolicyInvalidation", err)
		return
	}
	plugincaps.PublishRBACPolicyInvalidation(ctx, port, roleID)
}

func (p *authorizationProxy) AreaBeyondCreator(ctx context.Context, permissions [][2]string) string {
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.AreaBeyondCreator", err)
		return "your role scope cannot be verified for a company-wide key"
	}
	return plugincaps.AreaBeyondCreator(ctx, port, permissions)
}

func (p *authorizationProxy) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.PassesDataScope")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.PassesDataScope", err)
		return false
	}
	return port.PassesDataScope(ctx, entity, item)
}

func (p *authorizationProxy) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.StripUnpermittedFields")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.StripUnpermittedFields", err)
		return map[string]any{}
	}
	return port.StripUnpermittedFields(ctx, entity, data, action)
}

func (p *authorizationProxy) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.StripReadRestrictedFields")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.StripReadRestrictedFields", err)
		return map[string]any{}
	}
	return port.StripReadRestrictedFields(ctx, entity, item)
}

func (p *authorizationProxy) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	ctx, span := observability.StartServiceSpan(ctx, "authorizationProxy.ApplyDataScopeToFilters")
	defer span.End()
	port, err := p.resolve(ctx)
	if err != nil {
		logAuthorizationResolveFailure(ctx, "authorizationProxy.ApplyDataScopeToFilters", err)
		out := make(map[string]any, len(filters)+1)
		for k, v := range filters {
			out[k] = v
		}
		out["id"] = noRecordID
		return out
	}
	return port.ApplyDataScopeToFilters(ctx, entity, filters)
}
