package tenant

import (
	"context"
	"strings"
)

// EffectiveRole returns the enriched base role, then the assigned role, then fallback.
func EffectiveRole(ctx context.Context, fallback string) string {
	scope := FromContext(ctx)
	if role := strings.TrimSpace(scope.BaseRoleType); role != "" {
		return role
	}
	if role := strings.TrimSpace(scope.Role); role != "" {
		return role
	}
	return fallback
}

// PolicyRole is the ERP role a policy table is written for. A till session's
// JWT carries its PIN tier as a pos_* marker instead, which a rule on
// "cashier" or "supervisor" never matches. The mapping is the one authcore
// gives the markers.
func PolicyRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "pos_cashier", "pos_user":
		return "cashier"
	case "pos_supervisor":
		return "supervisor"
	case "pos_admin":
		return "company_admin"
	}
	return role
}
