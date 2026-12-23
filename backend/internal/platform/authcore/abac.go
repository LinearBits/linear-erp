package authcore

import (
	"context"
	"sync"
)

// ABACEvaluator evaluates Attribute-Based Access Control (ABAC) restrictions
// stored in the roles.restrictions column (added by migration 000243) against
// the current request context.
//
// It is invoked AFTER the RBAC check grants access, allowing ABAC to further
// restrict permissions based on runtime context attributes (e.g. data scope,
// time-of-day, department). Returning false causes CheckPermission to return
// a Forbidden error.
//
// Register an implementation via SetABACEvaluator once at startup.
// app bootstrap wires NewRolePolicyABACEvaluator() to evaluate roles.restrictions.
type ABACEvaluator interface {
	// EvaluateRestrictions checks whether the ABAC restrictions on the role
	// (a custom role by roleID, a built-in one by roleType) permit the given resource+action combination in
	// the current request context. Returns true if permitted or if no
	// applicable restrictions exist for this role/resource/action.
	EvaluateRestrictions(ctx context.Context, roleID, roleType, resource string, action Action) bool
}

var (
	abacMu         sync.RWMutex
	globalABACEval ABACEvaluator
)

// SetABACEvaluator registers the ABAC evaluator used by ResolvePermission.
// Safe to call concurrently; replaces any previously registered evaluator.
// Call once at startup from the module initializer that loads role data.
func SetABACEvaluator(e ABACEvaluator) {
	abacMu.Lock()
	globalABACEval = e
	abacMu.Unlock()
}

func getABACEvaluator() ABACEvaluator {
	abacMu.RLock()
	defer abacMu.RUnlock()
	return globalABACEval
}
