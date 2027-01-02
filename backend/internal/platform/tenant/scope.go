package tenant

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// SanitizeID returns an empty string if the ID is a known frontend placeholder
// like "undefined", "null", or empty. Otherwise returns the trimmed ID.
func SanitizeID(id string) string {
	id = strings.TrimSpace(id)
	s := strings.ToLower(id)
	if s == "" || s == "undefined" || s == "null" {
		return ""
	}
	return id // Return original case if it's a real ID
}

// IsEntityWithoutCompanyScope reports whether the entity table lacks a company_id column.
func IsEntityWithoutCompanyScope(entityKey string) bool {
	return !entitypolicy.IsCompanyScoped(entityKey)
}

// EnforceTenantScope injects tenant_id (and optionally company_id) from the
// request context into the filters map, preventing cross-tenant data access.
// It also strips scope fields for entities whose tables lack those columns.
// For the "tenant" entity, tenant-scoped users see only their own tenant row.
func EnforceTenantScope(ctx context.Context, entity string, filters map[string]any) map[string]any {
	scope := FromContext(ctx)
	key := entitypolicy.NormalizeEntity(entity)
	behavior := entitypolicy.GetBehavior(key)
	// Copy input first so callers can safely reuse filter maps across goroutines.
	out := maps.CloneAny(filters)
	// Strip columns that don't exist on this entity's table (avoids SQL errors).
	if !behavior.CompanyScoped {
		delete(out, "company_id")
	}
	if !behavior.TenantScoped {
		delete(out, "tenant_id")
	}
	// Sanitize any invalid placeholder strings from the frontend payload
	if cIDStr, ok := out["company_id"].(string); ok {
		lower := strings.ToLower(strings.TrimSpace(cIDStr))
		if lower == "undefined" || lower == "null" || lower == "" {
			delete(out, "company_id")
		}
	}

	if scope.TenantID == "" && scope.CompanyID == "" {
		return out
	}
	if scope.TenantID != "" {
		if key == "tenant" {
			// Platform admins can see all tenants; don't restrict to the current scope.
			if scope.IsPlatformSuperUser() || scope.IsSuperAdmin() {
				// No restriction
			} else {
				// Tenants table has no tenant_id; filter by the row id instead.
				out["id"] = scope.TenantID
			}
		} else if behavior.TenantScoped {
			// Platform admins and platform_admin roles (platform superusers) can access global-level entities
			// without having their query restricted to a specific tenant_id from headers/context.
			// This prevents stale session headers from locking out admins during identity resolution.
			if (key == "userrole" || behavior.Global) && (scope.IsPlatformSuperUser() || scope.IsSuperAdmin()) {
				// Skip injection for cross-tenant lookups
			} else {
				out["tenant_id"] = scope.TenantID
			}
		}
	}
	if behavior.CompanyScoped {
		if cID := SanitizeID(scope.CompanyID); cID != "" {
			out["company_id"] = cID
		}
	}
	return out
}

type contextKey string

const scopeKey contextKey = "tenant_scope"

// Scope represents the authenticated tenant context for the current request.
// It is extracted from JWT claims and optionally enriched with company-level
// information from request headers or body.
type Scope struct {
	TenantID     string
	CompanyID    string
	UserID       string
	Role         string
	BaseRoleType string // custom role inheritance base (from enriched JWT)
	EmployeeID   string // employee identity (from enriched JWT, avoids DB lookup)
	RoleID       string // custom role record ID (from enriched JWT)
	// Role, BaseRoleType and RoleID are the strongest role the caller holds
	// here; Held is the rest (nil for one role in every branch). A
	// permission, limit or record rule goes through Grants, which returns
	// every role.
	Held       *HeldRoles
	CustomerID string
	SignupMode string
	// TillRegisterID is the register a till sign-in is bound to (empty for
	// any other sign-in): such a caller opens sessions only on it.
	TillRegisterID string

	// Impersonation metadata: set when a platform admin accesses a tenant context.
	ImpersonatorID   string
	ImpersonatorRole string
	// DelegatedPlatformOperator marks an embedded non-owner erp-platform
	// delegate acting via the platform console, so handlers can block
	// owner-only or credential-takeover mutations.
	DelegatedPlatformOperator bool
	// PlatformOwner marks the signed-in LinearBits Platform Owner acting inside
	// a tenant workspace so plan/module/subscription paywalls never apply.
	PlatformOwner bool
}

const (
	SignupModeUnknown         = ""
	SignupModeCustomer        = "customer"
	SignupModeTenantBootstrap = "tenant_bootstrap"
)

// NormalizeRoleForScope maps role strings to canonical storage/JWT roles.
// Prefer claimTenantID from JWT claims (not host-injected impersonation tenant).
func NormalizeRoleForScope(role string, claimTenantID string) string {
	r := strings.ToLower(strings.TrimSpace(role))
	return r
}

// Validate returns an error if the scope is missing required fields.
// Cross-tenant platform admins (IsPlatformSuperUser) may have empty TenantID.
func (s Scope) Validate() error {
	if strings.TrimSpace(s.UserID) == "" {
		return fmt.Errorf("user_id is required in scope")
	}
	if SanitizeID(s.TenantID) == "" && !s.IsPlatformSuperUser() && !s.IsSetupAdmin() {
		return fmt.Errorf("tenant_id is required in scope")
	}
	return nil
}

// IsPlatformAdminRole reports whether the scope role acts as cross-tenant platform operator.
func IsPlatformAdminRole(role string) bool {
	r := strings.ToLower(strings.TrimSpace(role))
	return r == "platform_admin"
}

// IsTenantAdminRole reports whether the role grants full authority within a tenant
// (e.g. tenant_admin, owner). These roles can switch to any company in their tenant
// even without a per-company user_roles row.
func IsTenantAdminRole(role string) bool {
	r := strings.ToLower(strings.TrimSpace(role))
	return r == "tenant_admin" || r == "owner" || r == "admin" || IsPlatformAdminRole(r)
}

// IsSuperAdmin returns true if the role is the platform operator tier (canonical: platform_admin).
func (s Scope) IsSuperAdmin() bool {
	return IsPlatformAdminRole(s.Role)
}

// IsPlatformSuperUser returns true when JWT has no tenant scope and the role is a platform admin.
// Such users can access /api/platform routes and, with headers, act in a tenant. A
// self-signup setup_admin is deliberately excluded: it is not a platform operator.
func (s Scope) IsPlatformSuperUser() bool {
	return s.TenantID == "" && IsPlatformAdminRole(s.Role)
}

// IsSetupAdmin returns true if the role is setup_admin (used for onboarding).
func (s Scope) IsSetupAdmin() bool {
	return strings.EqualFold(strings.TrimSpace(s.Role), "setup_admin")
}

// WithScope stores a Scope in the context.
func WithScope(ctx context.Context, s Scope) context.Context {
	s.TenantID = SanitizeID(strings.TrimSpace(s.TenantID))
	s.CompanyID = SanitizeID(s.CompanyID)
	s.UserID = strings.TrimSpace(s.UserID)
	ctx = context.WithValue(ctx, scopeKey, s)
	if s.ImpersonatorID != "" {
		ctx = logging.WithImpersonator(ctx, s.ImpersonatorID, s.ImpersonatorRole)
	}
	return ctx
}

// DetachedScopeContext creates a new background-rooted context for work that
// must outlive src while preserving correlation metadata from src and attaching
// the provided tenant scope for downstream auth/logging/audit consumers.
func DetachedScopeContext(src context.Context, module, operation string, scope Scope) context.Context {
	ctx := logging.DetachedOperationContext(src, module, operation)
	ctx = WithScope(ctx, scope)
	return logging.WithAuditScope(ctx, scope.TenantID, scope.CompanyID, scope.UserID)
}

// FromContext retrieves the Scope from the context. Returns a zero Scope if
// not set (unauthenticated requests).
func FromContext(ctx context.Context) Scope {
	if s, ok := ctx.Value(scopeKey).(Scope); ok {
		return s
	}
	return Scope{}
}

// BackfillScope fills empty tenant/company IDs from the authenticated context scope.
func BackfillScope(ctx context.Context, tenantID, companyID *string) {
	if tenantID == nil || companyID == nil {
		return
	}
	scope := FromContext(ctx)
	if *tenantID == "" {
		*tenantID = scope.TenantID
	}
	if *companyID == "" {
		*companyID = scope.CompanyID
	}
}

// MustFromContext retrieves the Scope from the context or panics. Use only in
// paths that are guaranteed to be behind authentication middleware.
func MustFromContext(ctx context.Context) Scope {
	s, ok := ctx.Value(scopeKey).(Scope)
	if !ok || (s.TenantID == "" && !s.IsPlatformSuperUser() && !s.IsSetupAdmin()) {
		panic("tenant.MustFromContext: no tenant scope in context")
	}
	return s
}

func stampScopeIDs(data map[string]any, tenantID, companyID string) map[string]any {
	if data == nil {
		data = map[string]any{}
	}
	if tid := SanitizeID(tenantID); tid != "" {
		data["tenant_id"] = tid
	}
	if cid := SanitizeID(companyID); cid != "" {
		data["company_id"] = cid
	}
	return data
}

// InjectFilters merges the tenant scope into a filters map, overriding any
// user-supplied tenant_id/company_id to prevent cross-tenant access.
// Prefer InjectScopedFilters when the target entity is known.
func (s Scope) InjectFilters(filters map[string]any) map[string]any {
	return s.InjectScopedFilters("", filters)
}

// InjectScopedFilters merges scope into filters respecting entity isolation traits.
func (s Scope) InjectScopedFilters(entity string, filters map[string]any) map[string]any {
	if strings.TrimSpace(entity) == "" {
		return stampScopeIDs(filters, s.TenantID, s.CompanyID)
	}
	ctx := WithScope(context.Background(), s)
	return EnforceTenantScope(ctx, entity, filters)
}

// InjectData merges the tenant scope into a data payload for create/update
// operations, ensuring tenant_id and company_id are always set.
// Prefer InjectScopedData when the target entity is known.
func (s Scope) InjectData(data map[string]any) map[string]any {
	return s.InjectScopedData("", data)
}

// InjectScopedData merges scope into a write payload respecting entity traits.
func (s Scope) InjectScopedData(entity string, data map[string]any) map[string]any {
	if data == nil {
		data = map[string]any{}
	}
	if strings.TrimSpace(entity) == "" {
		return stampScopeIDs(data, s.TenantID, s.CompanyID)
	}

	key := entitypolicy.NormalizeEntity(entity)
	behavior := entitypolicy.GetBehavior(key)
	if !behavior.CompanyScoped {
		delete(data, "company_id")
	}
	if !behavior.TenantScoped {
		delete(data, "tenant_id")
	}
	if s.TenantID == "" && s.CompanyID == "" {
		return data
	}
	if s.TenantID != "" {
		if key == "tenant" {
			if tid := SanitizeID(s.TenantID); tid != "" {
				data["id"] = tid
			}
		} else if behavior.TenantScoped {
			if (key == "userrole" || behavior.Global) && (s.IsPlatformSuperUser() || s.IsSuperAdmin()) {
				// Platform operators may create global rows without tenant_id.
			} else {
				data["tenant_id"] = SanitizeID(s.TenantID)
			}
		}
	}
	if behavior.CompanyScoped {
		if cid := SanitizeID(s.CompanyID); cid != "" {
			data["company_id"] = cid
		}
	}
	return data
}

// ResolvedScope holds the effective tenant and company IDs after resolving
// request-provided values against the context scope, plus user identity.
type ResolvedScope struct {
	Scope
}

type ResolveScopeOptions struct {
	AllowBodyTenantWhenContextEmpty bool
}

func defaultResolveScopeOptions() ResolveScopeOptions {
	return ResolveScopeOptions{
		// Fail closed by default: authenticated paths must derive tenant scope from
		// trusted context, not caller-controlled payloads.
		AllowBodyTenantWhenContextEmpty: false,
	}
}

// ResolveScope merges request-provided tenant/company IDs with the context
// scope. Returns an error if the request tries to access a scope outside the
// caller's context.
func ResolveScope(ctx context.Context, requestTenantID, requestCompanyID string) (ResolvedScope, error) {
	return ResolveScopeWithOptions(ctx, requestTenantID, requestCompanyID, defaultResolveScopeOptions())
}

// ResolveFromPayload extracts tenant_id/company_id from a map payload (or filters)
// and merges them with context scope via ResolveScope.
func ResolveFromPayload(ctx context.Context, payload map[string]any) (ResolvedScope, error) {
	return ResolveScope(ctx, payloadString(payload, "tenant_id"), payloadString(payload, "company_id"))
}

func payloadString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case fmt.Stringer:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}

// CompanyAccessChecker reports whether the request's user may act in companyID.
type CompanyAccessChecker func(ctx context.Context, companyID string) (bool, error)

type companyAccessCheckerKey struct{}

// WithCompanyAccessChecker installs the check ResolveScope runs before adopting
// a request-body company_id when the caller's scope carries no company.
func WithCompanyAccessChecker(ctx context.Context, check CompanyAccessChecker) context.Context {
	return context.WithValue(ctx, companyAccessCheckerKey{}, check)
}

// ResolveScopeWithOptions merges request-provided tenant/company IDs with context
// scope using endpoint-specific policies.
func ResolveScopeWithOptions(
	ctx context.Context,
	requestTenantID, requestCompanyID string,
	opts ResolveScopeOptions,
) (ResolvedScope, error) {
	scope := FromContext(ctx)
	effectiveTenantID := SanitizeID(strings.TrimSpace(scope.TenantID))
	reqTenantID := SanitizeID(strings.TrimSpace(requestTenantID))
	if reqTenantID == "undefined" || reqTenantID == "null" {
		reqTenantID = ""
	}
	if effectiveTenantID == "" && !opts.AllowBodyTenantWhenContextEmpty && !scope.IsPlatformSuperUser() {
		reqTenantID = ""
	}
	if effectiveTenantID != "" && reqTenantID != "" && reqTenantID != effectiveTenantID {
		return ResolvedScope{}, ScopeMismatchError("tenant_id")
	}
	if effectiveTenantID == "" {
		effectiveTenantID = reqTenantID
	}

	effectiveCompanyID := strings.TrimSpace(scope.CompanyID)
	reqCompanyID := strings.TrimSpace(requestCompanyID)
	if reqCompanyID == "undefined" || reqCompanyID == "null" {
		reqCompanyID = ""
	}
	if effectiveCompanyID != "" && reqCompanyID != "" && reqCompanyID != effectiveCompanyID {
		return ResolvedScope{}, ScopeMismatchError("company_id")
	}
	if effectiveCompanyID == "" && reqCompanyID != "" {
		// A company named only by the request body is adopted after the same
		// membership check X-Company-ID gets (when the request installed one).
		if check, ok := ctx.Value(companyAccessCheckerKey{}).(CompanyAccessChecker); ok && check != nil {
			allowed, err := check(ctx, reqCompanyID)
			if err != nil {
				return ResolvedScope{}, err
			}
			if !allowed {
				return ResolvedScope{}, CompanyAccessDeniedError()
			}
		}
		effectiveCompanyID = reqCompanyID
	}

	return ResolvedScope{
		Scope: Scope{
			TenantID:                  effectiveTenantID,
			CompanyID:                 effectiveCompanyID,
			UserID:                    scope.UserID,
			Role:                      scope.Role,
			BaseRoleType:              scope.BaseRoleType,
			EmployeeID:                scope.EmployeeID,
			RoleID:                    scope.RoleID,
			Held:                      scope.Held,
			CustomerID:                scope.CustomerID,
			TillRegisterID:            scope.TillRegisterID,
			SignupMode:                scope.SignupMode,
			ImpersonatorID:            scope.ImpersonatorID,
			ImpersonatorRole:          scope.ImpersonatorRole,
			DelegatedPlatformOperator: scope.DelegatedPlatformOperator,
			PlatformOwner:             scope.PlatformOwner,
		},
	}, nil
}
