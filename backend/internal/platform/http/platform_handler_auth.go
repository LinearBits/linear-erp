package http

import "strings"

// authEntityCollectionOps are the generic /entities/{Name}/… verbs that operate
// on a collection (list/filter/create). Item routes (/{id}, /{id}/archive, …)
// are not listed: prefix-matching those let a tenant-less setup_admin open
// another tenant's row by UUID.
var authEntityCollectionOps = map[string]bool{
	"list":        true,
	"schema":      true,
	"lifecycle":   true,
	"filter":      true,
	"search":      true,
	"bulk-create": true,
	"bulk-update": true,
	"bulk-delete": true,
}

// isAuthPathWithoutTenant returns true if the path is an authentication or identity endpoint that does not require a tenant context.
func isAuthPathWithoutTenant(path, pathNorm string) bool {
	if authPathsWithoutTenant[path] || authPathsWithoutTenant[pathNorm] {
		return true
	}

	for k := range authPathsWithoutTenant {
		if strings.HasPrefix(k, "/entities/") {
			if entityCollectionAuthPath(k, path) || entityCollectionAuthPath(k, pathNorm) {
				return true
			}
			continue
		}
		if strings.HasPrefix(path, k+"/") || strings.HasPrefix(pathNorm, k+"/") {
			return true
		}
	}
	return false
}

func entityCollectionAuthPath(prefix, path string) bool {
	if path == prefix || path == prefix+"/" {
		return true
	}
	if !strings.HasPrefix(path, prefix+"/") {
		return false
	}
	rest := strings.Trim(strings.TrimPrefix(path, prefix+"/"), "/")
	if rest == "" {
		return true
	}
	op, extra, found := strings.Cut(rest, "/")
	if found && extra != "" {
		return false
	}
	return authEntityCollectionOps[op]
}

// AllowsAuthPathWithoutTenant reports whether a request path may run without
// tenant scope (public signup, password reset, host availability, etc.).
// Accepts either a full /api/v1/... path or a router-relative path.
func AllowsAuthPathWithoutTenant(path string) bool {
	path = strings.TrimSuffix(path, "/")
	pathNorm := path
	if strings.HasPrefix(path, "/api/v1") {
		pathNorm = "/" + strings.TrimPrefix(strings.TrimPrefix(path, "/api/v1"), "/")
	}
	return isAuthPathWithoutTenant(path, pathNorm)
}

// AllowsAuthFunctionWithoutTenant reports whether a registered function name is
// on the public/auth allow-list that may run without tenant scope.
func AllowsAuthFunctionWithoutTenant(fnName string) bool {
	fnName = strings.TrimSpace(fnName)
	if fnName == "" {
		return false
	}
	return AllowsAuthPathWithoutTenant("/functions/"+fnName) ||
		AllowsAuthPathWithoutTenant("/functions/"+strings.ToLower(fnName))
}
