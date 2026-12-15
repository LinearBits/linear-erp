// Package capabilities adapts auth's services and user store to the
// plugincaps ports other modules resolve from the service registry.
package capabilities

import (
	"context"
	"strings"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// authorizationPort adapts auth's role data to plugincaps.AuthorizationPort. It
// holds an injected pluginkit.PermissionEngine instead of calling
// platform/authcore package-level functions directly, so the RBAC/ABAC engine
// is a swappable dependency rather than global state baked into this adapter.
type authorizationPort struct {
	repo   plugincaps.CRUDPort
	engine pluginkit.PermissionEngine
}

// NewAuthorizationPort creates the auth.authorization capability adapter,
// backed by the given permission engine (production wiring passes
// NewAuthcorePermissionEngine(); tests may inject a fake).
func NewAuthorizationPort(repo plugincaps.CRUDPort, engine pluginkit.PermissionEngine) plugincaps.AuthorizationPort {
	return &authorizationPort{repo: repo, engine: engine}
}

// Authorize checks req.UserID's permission. When that user is not the
// session's caller (e.g. the manager behind an approval token) the check runs
// against the user's own active role in the tenant/company, never the
// caller's. Contexts without a session user keep the context's role.
func (p *authorizationPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	resource := req.Resource
	action := p.engine.NormalizeAction(req.Action)
	if action == "" {
		action = string(platformauth.ActionView)
	}
	checkCtx := ctx
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	// Evaluate req.UserID's own role whenever it is not the caller, including
	// system contexts that carry no caller and no role (e.g. a workflow run
	// acting for its owner).
	if uid := strings.TrimSpace(req.UserID); uid != "" && uid != caller &&
		(caller != "" || tenant.FromContext(ctx).Role == "") {
		userCtx, ok := p.scopeForUser(ctx, uid, req.TenantID, req.CompanyID)
		if !ok {
			return plugincaps.AuthorizeResult{Allowed: false, Reason: "user has no active role in this tenant/company"}
		}
		checkCtx = userCtx
	}
	if err := p.engine.CheckPermission(checkCtx, resource, action); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

// scopeForUser returns ctx carrying userID's own effective role for the
// tenant/company (defaulting to the caller's), or false when the user holds
// no active role there.
func (p *authorizationPort) scopeForUser(ctx context.Context, userID, tenantID, companyID string) (context.Context, bool) {
	caller := tenant.FromContext(ctx)
	if tenantID = strings.TrimSpace(tenantID); tenantID == "" {
		tenantID = caller.TenantID
	}
	if companyID = strings.TrimSpace(companyID); companyID == "" {
		companyID = caller.CompanyID
	}
	if p.repo == nil || tenantID == "" {
		return ctx, false
	}
	lookupCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	items, err := p.activeUserRolesForCompany(ctx, tenantID, companyID, map[string]any{
		"auth_user_id": userID,
		"is_active":    true,
		"tenant_id":    tenantID,
	}, 100, 0)
	if err != nil {
		return ctx, false
	}
	target := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID}
	best := selectEffectiveUserRoleForScope(items, target, time.Now().UTC())
	if best == nil {
		return ctx, false
	}
	target.Role = strings.TrimSpace(conv.AsString(best["role_type"]))
	target.RoleID = strings.TrimSpace(conv.AsString(best["role_id"]))
	target.BaseRoleType = strings.TrimSpace(conv.AsString(best["base_role_type"]))
	if target.BaseRoleType == "" && target.RoleID != "" {
		// Same fallback as the login role resolution: a custom-role assignment
		// without its own base_role_type inherits the role's.
		if roles, err := p.repo.ListData(lookupCtx, "Role", map[string]any{"id": target.RoleID}, 1, 0); err == nil && len(roles) > 0 {
			target.BaseRoleType = strings.TrimSpace(conv.AsString(roles[0]["base_role_type"]))
		}
	}
	if target.Role == "" {
		target.Role = target.BaseRoleType
	}
	if target.Role == "" {
		return ctx, false
	}
	target.Role = tenant.NormalizeRoleForScope(target.Role, conv.AsString(best["tenant_id"]))
	// The permission engine reads the role from the request's JWT claims before
	// the tenant scope, so the caller's claims must be replaced too; otherwise
	// the check silently evaluates the caller instead of userID.
	userClaims := &platformauth.Claims{
		UserID:       userID,
		TenantID:     tenantID,
		CompanyID:    strings.TrimSpace(conv.AsString(best["company_id"])),
		Role:         target.Role,
		RoleID:       target.RoleID,
		BaseRoleType: target.BaseRoleType,
	}
	return context.WithValue(tenant.WithScope(ctx, target), platformauth.ClaimsContextKey, userClaims), true
}

func (p *authorizationPort) CheckPermission(ctx context.Context, resource string, action string) error {
	normalized := p.engine.NormalizeAction(action)
	if normalized == "" {
		normalized = string(platformauth.ActionView)
	}
	return p.engine.CheckPermission(ctx, resource, normalized)
}

func (p *authorizationPort) CheckPermissionWithLimits(ctx context.Context, resource string, action string) (plugincaps.RoleLimits, error) {
	normalized := p.engine.NormalizeAction(action)
	if normalized == "" {
		normalized = string(platformauth.ActionView)
	}
	return p.engine.CheckPermissionWithLimits(ctx, resource, normalized)
}

// RoleLimitsForUser implements plugincaps.UserRoleLimitsResolver: req.UserID's
// permission and role limits for req.Resource/req.Action under that user's own
// active role in the tenant/company (e.g. an approver's refund limit).
func (p *authorizationPort) RoleLimitsForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	uid := strings.TrimSpace(req.UserID)
	if uid == "" {
		return plugincaps.RoleLimits{}, apperr.Forbidden("a user is required to resolve role limits")
	}
	userCtx, ok := p.scopeForUser(ctx, uid, req.TenantID, req.CompanyID)
	if !ok {
		return plugincaps.RoleLimits{}, apperr.Forbidden("user has no active role in this tenant/company")
	}
	return p.CheckPermissionWithLimits(userCtx, req.Resource, req.Action)
}

// ContextForUser implements plugincaps.UserContextResolver: ctx carrying
// req.UserID's own active role in the tenant/company, for a job that acts for
// that user (a workflow run acting for its owner).
func (p *authorizationPort) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	uid := strings.TrimSpace(req.UserID)
	if uid == "" {
		return nil, apperr.Forbidden("a user is required to act on their behalf")
	}
	userCtx, ok := p.scopeForUser(ctx, uid, req.TenantID, req.CompanyID)
	if !ok {
		return nil, apperr.Forbidden("user has no active role in this tenant/company")
	}
	return userCtx, nil
}

// EffectivePermissionsForRole implements plugincaps.RolePermissionResolver: it
// returns the resource→action→granted map for an explicit role, with no UserRole
// lookup. Used by POS cashier login to resolve a standalone (pos_role-only)
// cashier's permissions.
func (p *authorizationPort) EffectivePermissionsForRole(ctx context.Context, role, roleID, baseRoleType string) map[string]map[string]bool {
	return p.engine.ListEffectivePermissions(ctx, role, roleID, baseRoleType)
}

func (p *authorizationPort) GetPermissions(ctx context.Context, userID, tenantID string) ([]string, error) {
	if p.repo == nil || strings.TrimSpace(userID) == "" {
		return nil, nil
	}
	filters := map[string]any{
		"auth_user_id": userID,
		"is_active":    true,
	}
	if tid := strings.TrimSpace(tenantID); tid != "" {
		filters["tenant_id"] = tid
	}
	items, err := p.repo.ListData(ctx, "UserRole", filters, 100, 0)
	if err != nil {
		return nil, err
	}

	scope := tenant.FromContext(ctx)
	role := scope.Role
	roleID := scope.RoleID
	baseRole := scope.BaseRoleType
	effectiveRole := selectEffectiveUserRoleForScope(items, scope, time.Now().UTC())
	if effectiveRole != nil {
		if rt, ok := effectiveRole["role_type"].(string); ok && rt != "" {
			role = rt
		}
		if rid, ok := effectiveRole["role_id"].(string); ok {
			roleID = rid
		}
		if br, ok := effectiveRole["base_role_type"].(string); ok {
			baseRole = br
		}
	}

	effective := p.engine.ListEffectivePermissions(ctx, role, roleID, baseRole)
	var perms []string
	for resource, actions := range effective {
		for action, granted := range actions {
			if granted {
				perms = append(perms, resource+":"+action)
			}
		}
	}
	return perms, nil
}

func selectEffectiveUserRoleForScope(items []map[string]any, scope tenant.Scope, now time.Time) map[string]any {
	best, _ := authrepo.SelectEffectiveUserRole(items, scope, now)
	return best
}

// PassesDataScope, StripUnpermittedFields, StripReadRestrictedFields, and
// ApplyDataScopeToFilters delegate to platform/authcore's row/field-level
// policy engine. This is the one sanctioned call site outside authcore's own
// package/tests: every other consumer (generic entity CRUD HTTP, other
// modules) must go through this AuthorizationPort instead of importing
// authcore directly.
func (p *authorizationPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return platformauth.PassesDataScope(ctx, entity, item)
}

func (p *authorizationPort) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	return platformauth.StripUnpermittedFields(ctx, entity, data, platformauth.Action(action))
}

func (p *authorizationPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return platformauth.StripReadRestrictedFields(ctx, entity, item)
}

func (p *authorizationPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.ApplyDataScopeToFilters(ctx, entity, filters)
}

var (
	_ plugincaps.AuthorizationPort      = (*authorizationPort)(nil)
	_ plugincaps.UserRoleLimitsResolver = (*authorizationPort)(nil)
	_ plugincaps.UserContextResolver    = (*authorizationPort)(nil)
)
