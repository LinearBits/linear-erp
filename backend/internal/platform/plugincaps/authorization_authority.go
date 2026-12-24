package plugincaps

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
)

// AuthorityRoleResolver is an optional extension of AuthorizationPort that
// returns the built-in role bounding an action that grants, changes, or
// removes another person's access (strongest role that itself allows action on
// resource).
type AuthorityRoleResolver interface {
	AuthorityRole(ctx context.Context, resource string, actions ...string) string
}

// AuthorityRole returns the caller's bounding built-in role through port,
// failing closed to "" when port is nil or does not implement
// AuthorityRoleResolver.
func AuthorityRole(ctx context.Context, port AuthorizationPort, resource string, actions ...string) string {
	resolver, ok := port.(AuthorityRoleResolver)
	if !ok || resolver == nil {
		return ""
	}
	return resolver.AuthorityRole(ctx, resource, actions...)
}

// CustomFieldVisibilityResolver is an optional extension of AuthorizationPort
// returning only the custom fields the caller's screens may show.
type CustomFieldVisibilityResolver interface {
	VisibleCustomFields(ctx context.Context, fields customfields.Fields) customfields.Fields
}

// VisibleCustomFields filters fields through port, failing closed to an empty
// slice when port is nil or does not implement CustomFieldVisibilityResolver.
func VisibleCustomFields(ctx context.Context, port AuthorizationPort, fields customfields.Fields) customfields.Fields {
	resolver, ok := port.(CustomFieldVisibilityResolver)
	if !ok || resolver == nil {
		return customfields.Fields{}
	}
	return resolver.VisibleCustomFields(ctx, fields)
}

// RBACPolicyInvalidator is an optional extension of AuthorizationPort that
// broadcasts RBAC/company access cache invalidation across replicas.
type RBACPolicyInvalidator interface {
	PublishRBACPolicyInvalidation(ctx context.Context, roleID string)
}

// PublishRBACPolicyInvalidation broadcasts policy invalidation through port
// when implemented.
func PublishRBACPolicyInvalidation(ctx context.Context, port AuthorizationPort, roleID string) {
	if invalidator, ok := port.(RBACPolicyInvalidator); ok && invalidator != nil {
		invalidator.PublishRBACPolicyInvalidation(ctx, roleID)
	}
}
