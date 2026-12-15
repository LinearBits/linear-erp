package types

import (
	"fmt"
	"strings"
)

// Known API key scopes (resource:action).
const (
	ScopeReadInventory  = "read:inventory"
	ScopeWriteInventory = "write:inventory"
	ScopeReadSales      = "read:sales"
	ScopeWriteSales     = "write:sales"
	ScopeReadFinance    = "read:finance"
	ScopeWriteFinance   = "write:finance"
	ScopeReadReports    = "read:reports"
)

var knownScopes = map[string]struct{}{
	ScopeReadInventory:  {},
	ScopeWriteInventory: {},
	ScopeReadSales:      {},
	ScopeWriteSales:     {},
	ScopeReadFinance:    {},
	ScopeWriteFinance:   {},
	ScopeReadReports:    {},
}

// scopePermissions maps each scope onto the RBAC resource/action a person
// must hold to grant it, and that the key's creator must keep holding for the
// key to keep it.
var scopePermissions = map[string][2]string{
	ScopeReadInventory:  {"stocklevel", "view"},
	ScopeWriteInventory: {"stocklevel", "edit"},
	ScopeReadSales:      {"sale", "view"},
	ScopeWriteSales:     {"sale", "edit"},
	ScopeReadFinance:    {"account", "view"},
	ScopeWriteFinance:   {"account", "edit"},
	ScopeReadReports:    {"report", "view"},
}

// ScopePermission returns the resource and action behind scope.
func ScopePermission(scope string) (resource, action string, ok bool) {
	perm, ok := scopePermissions[strings.ToLower(strings.TrimSpace(scope))]
	return perm[0], perm[1], ok
}

// ValidateScopes normalizes and validates scope strings.
func ValidateScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, fmt.Errorf("at least one scope is required")
	}
	out := make([]string, 0, len(scopes))
	seen := map[string]struct{}{}
	for _, s := range scopes {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		if _, ok := knownScopes[s]; !ok {
			return nil, fmt.Errorf("unknown scope: %s", s)
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("at least one scope is required")
	}
	return out, nil
}
