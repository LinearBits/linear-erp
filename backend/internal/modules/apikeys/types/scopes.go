package types

import (
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The scopes that cover several kinds of record at once. A key can also be
// given one kind at a time (plugincaps.APIKeyAreas).
const (
	ScopeReadInventory  = "read:inventory"
	ScopeWriteInventory = "write:inventory"
	ScopeReadSales      = "read:sales"
	ScopeWriteSales     = "write:sales"
	ScopeReadFinance    = "read:finance"
	ScopeWriteFinance   = "write:finance"
	ScopeReadReports    = "read:reports"
)

// scopePermissions maps each of those onto the RBAC resource/action a person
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

// SetScopes lists the scopes that cover several kinds of record.
func SetScopes() []string {
	return []string{
		ScopeReadSales, ScopeWriteSales, ScopeReadInventory, ScopeWriteInventory,
		ScopeReadFinance, ScopeWriteFinance, ScopeReadReports,
	}
}

// Scope is what one scope of a key stands for.
type Scope struct {
	// Permissions are the resource/action pairs its creator must hold.
	Permissions [][2]string
	// Whole is set for a scope over one kind of record: its creator must reach
	// all of those records and every field (plugincaps.AreaBeyondCreator).
	Whole bool
}

// ReadScope explains a scope, or reports that there is no such scope.
func ReadScope(scope string) (Scope, bool) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if perm, ok := scopePermissions[scope]; ok {
		return Scope{Permissions: [][2]string{perm}}, true
	}
	verb, resource, _ := strings.Cut(scope, ":")
	area, ok := plugincaps.APIKeyAreaOf(resource)
	if !ok || (verb != "read" && (verb != "write" || !area.Writes())) {
		return Scope{}, false
	}
	return Scope{Permissions: area.Permissions(verb == "write"), Whole: true}, true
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
		if _, ok := ReadScope(s); !ok {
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
