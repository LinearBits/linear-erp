package openapicontract

import (
	"net/http"
	"strings"
)

// MutationProbeFunctions are high-blast-radius mutations probed with an empty
// JSON body so handlers fail closed on missing required fields instead of
// executing irreversible work with synthesized placeholder IDs.
var MutationProbeFunctions = map[string]bool{
	"assignSuperAdmin":        true,
	"assignTenantAdmin":       true,
	"provisionNewTenant":      true,
	"deleteTenantSsoConfig":   true,
	"deleteTenantWorkspace":   true,
	"resetPasswordWithToken":  true,
	"resetUserPassword":       true,
	"sendPasswordResetEmail":  true,
	"changeEmployeePIN":       true,
	"changeEmployeePINDirect": true,
	"deleteUser":              true,
}

// infraPathPrefixes are operational endpoints (docs, health, metrics) that
// return non-JSON bodies by design; Classify allows non-JSON for these paths.
var infraPathPrefixes = []string{
	"/metrics",
	"/docs",
	"/openapi.json",
	"/health",
	"/healthz",
	"/startupz",
	"/readyz",
	"/livez",
}

// SharedSkip is the baseline SkipFunc applied by both the in-process and
// live contract harnesses. Only platform superuser write mutations are
// skipped outright; infra, WebSocket, billing webhooks, and mutation-probe
// functions are exercised via Runner with safe classification instead.
func SharedSkip() SkipFunc {
	return func(op Operation, module string) (bool, string) {
		if strings.HasPrefix(op.PathTemplate, "/api/platform") && op.Method != http.MethodGet {
			return true, "denylisted: platform superuser mutation"
		}
		return false, ""
	}
}

// ComposeSkip returns a SkipFunc that skips an operation if any of funcs
// would skip it, short-circuiting (and returning that func's reason) on the
// first match.
func ComposeSkip(funcs ...SkipFunc) SkipFunc {
	return func(op Operation, module string) (bool, string) {
		for _, f := range funcs {
			if f == nil {
				continue
			}
			if skip, reason := f(op, module); skip {
				return true, reason
			}
		}
		return false, ""
	}
}

func isInfraPath(pathTemplate string) bool {
	// Strip the "/api/v1" mount if present so prefixes match regardless of
	// whether the infra endpoint is mounted at the root or under /api.
	p := pathTemplate
	for _, prefix := range []string{"/api/v1/public", "/api/v1", "/api/platform", "/api"} {
		if rest, ok := cutPrefix(p, prefix); ok {
			p = rest
			break
		}
	}
	for _, prefix := range infraPathPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") || strings.HasPrefix(pathTemplate, prefix) {
			return true
		}
	}
	return false
}
