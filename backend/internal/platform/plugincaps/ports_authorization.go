package plugincaps

import (
	"context"
)

// ---------------------------------------------------------------------------
// auth.authorization
// ---------------------------------------------------------------------------

// AuthorizeRequest is a request to check whether a user can perform an action.
type AuthorizeRequest struct {
	UserID    string // required: user ID
	TenantID  string // required: tenant scope
	CompanyID string // optional: company scope (nil = cross-company check)
	Action    string // required: action code (e.g., "create_sale", "approve_discount")
	Resource  string // required: resource type (e.g., "Sale", "Invoice", "Customer")
}

// AuthorizeResult is the outcome of an authorization check.
type AuthorizeResult struct {
	Allowed bool   // whether the action is permitted
	Reason  string // explanation (e.g., "insufficient role" or "disabled for this tenant")
}

// RoleLimits defines operational limits per role for security-sensitive operations.
// Mirrors platformauth.RoleLimits so modules can consume limits via AuthorizationPort
// without importing platform/auth.
type RoleLimits struct {
	MaxDiscountPercent float64
	CanVoidSale        bool
	CanRefund          bool
	MaxRefundAmount    float64
	CanAdjustStock     bool
	MaxStockAdjustment int
	CanApproveOrders   bool
	CanManageUsers     bool
	CanExportData      bool
	CanConfigureSystem bool
	// DiscountTier: cashier, supervisor, manager or "" (authcore.RoleLimits).
	DiscountTier string
	// Discounts lists each role's own tier and percentage for a person with
	// several roles; read them through DiscountCap.
	Discounts []DiscountLimit
	// Roles are the built-in roles behind the permission when a person has
	// several, strongest first. Read them through RolesOr.
	Roles []string
}

// RolesOr are the roles that give the caller the permission these limits came
// with, or role alone for a caller with one role. A rule written per role
// (a decision table on "cashier") is asked about each of them.
func (l RoleLimits) RolesOr(role string) []string {
	if len(l.Roles) == 0 {
		return []string{role}
	}
	return l.Roles
}

// DiscountLimit is one role's discount tier and built-in maximum percentage.
type DiscountLimit struct {
	Tier    string
	Percent float64
}

// DiscountCap is the largest discount percentage any of the caller's roles may
// give. companyCap answers the company's cap for a tier, given the role's
// built-in one.
func (l RoleLimits) DiscountCap(companyCap func(tier string, builtIn float64) float64) float64 {
	if len(l.Discounts) == 0 {
		return companyCap(l.DiscountTier, l.MaxDiscountPercent)
	}
	best := companyCap(l.Discounts[0].Tier, l.Discounts[0].Percent)
	for _, d := range l.Discounts[1:] {
		best = max(best, companyCap(d.Tier, d.Percent))
	}
	return best
}

// AuthorizationPort is the authorization (permission) checking capability. Provided
// by the auth plugin. Consumers use this to gate business operations.
type AuthorizationPort interface {
	// Authorize checks whether a user can perform an action on a resource.
	Authorize(ctx context.Context, req AuthorizeRequest) AuthorizeResult
	// CheckPermission is the context-scoped convenience used by HTTP handlers.
	// Subject is taken from ctx (JWT/tenant scope). Returns nil if allowed.
	CheckPermission(ctx context.Context, resource string, action string) error
	// CheckPermissionWithLimits performs RBAC plus role-limit resolution.
	CheckPermissionWithLimits(ctx context.Context, resource string, action string) (RoleLimits, error)
	// GetPermissions optionally queries the set of permissions granted to a user in a tenant.
	GetPermissions(ctx context.Context, userID, tenantID string) ([]string, error)
	// PassesDataScope reports whether item is within the caller's row-level
	// data scope for entity (resolved from ctx). Records failing this check
	// must be treated as not found / forbidden by the caller.
	PassesDataScope(ctx context.Context, entity string, item map[string]any) bool
	// StripUnpermittedFields removes fields the caller's role may not write
	// for entity/action per the field_permissions policy, returning the
	// filtered payload.
	StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any
	// StripReadRestrictedFields removes fields the caller's role may not read
	// for entity per the field_permissions policy.
	StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any
	// ApplyDataScopeToFilters augments filters with the caller's row-level
	// data-scope constraints for entity (resolved from ctx).
	ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any
}
