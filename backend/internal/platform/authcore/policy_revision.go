package authcore

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

var policyRevisionCounter atomic.Uint64

// BumpPolicyRevision increments the in-process RBAC policy revision counter.
// Called on role/custom-role/user-role mutations; peers bump via Redis invalidation subscriber.
func BumpPolicyRevision() uint64 {
	return policyRevisionCounter.Add(1)
}

// CurrentPolicyRevision returns the local RBAC policy revision counter.
func CurrentPolicyRevision() uint64 {
	return policyRevisionCounter.Load()
}

// PermissionRevisionBaseFromClaims returns the stable base string used before
// FormatPermissionRevision. It relies exclusively on the JWT PermissionsHash.
func PermissionRevisionBaseFromClaims(c *claims.Claims) string {
	if c == nil {
		return ""
	}
	return strings.TrimSpace(c.PermissionsHash)
}

// FormatPermissionRevision combines JWT/base identity with the policy revision counter.
func FormatPermissionRevision(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return fmt.Sprintf("v:%d", CurrentPolicyRevision())
	}
	return fmt.Sprintf("%s:v:%d", base, CurrentPolicyRevision())
}
