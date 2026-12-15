package http

import (
	"context"
	"fmt"
	"sort"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// hasExplicitPolicy reports whether p is an intentional authorization decision
// rather than the zero-value Permission that registry.Register stores when a
// function is registered without WithPermission/WithAllowAll. An un-annotated
// function yields Permission{} (empty Resource/Action, AllowAll=false); that is
// NOT an explicit policy and must be treated as missing (DEF-060).
func hasExplicitPolicy(p functions.Permission) bool {
	return p.AllowAll || strings.TrimSpace(p.Resource) != ""
}

// MissingFunctionRPCPolicies returns registered function names from reg that lack an
// explicit permission policy. Because registry.Register always stores a (possibly
// zero-value) Permission entry, GetPermission returns ok=true even for un-annotated
// functions; this also flags those zero-value entries so an accidental
// platform-admin-only gate (from CheckPermission(ctx,"","")) cannot hide here.
// Used in tests and by AssertFunctionRPCPolicies.
func MissingFunctionRPCPolicies(reg *functions.Registry) []string {
	names := reg.Names()
	sort.Strings(names)
	var missing []string
	for _, name := range names {
		p, ok := reg.GetPermission(name)
		if !ok || !hasExplicitPolicy(p) {
			missing = append(missing, name)
		}
	}
	return missing
}

// AssertFunctionRPCPolicies returns an error if any registered function RPC lacks
// an explicit permission policy. Intended to be called once at startup (fail-fast)
// so that authorization for every function is declared intentionally rather than
// inherited from a zero-value Permission (DEF-060).
func AssertFunctionRPCPolicies(reg *functions.Registry) error {
	missing := MissingFunctionRPCPolicies(reg)
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf(
		"function RPC permission policy missing for %d function(s): %s "+
			"(every Register call must declare WithPermission or WithAllowAll)",
		len(missing), strings.Join(missing, ", "),
	)
}

// customerSafeFunctionResources are the permission resources whose functions a
// customer-role (portal) session may call: app-shell plumbing only.
var customerSafeFunctionResources = map[string]bool{
	"plugins":      true,
	"notification": true,
}

// ensureFunctionPermission checks the function-level RBAC policy via the
// injected AuthorizationPort (the host-resolved capability, not a direct
// platform/authcore call — see plugincaps.AuthorizationPort).
// It returns an error if the caller lacks the required resource permission
// or the function has no explicit policy.
func ensureFunctionPermission(ctx context.Context, authz plugincaps.AuthorizationPort, reg *functions.Registry, fnName string) error {
	if reg == nil {
		return apperr.Forbidden("insufficient permissions for unregistered function: " + fnName)
	}
	req, ok := reg.GetPermission(fnName)
	if !ok || !hasExplicitPolicy(req) {
		// Either no entry, or a zero-value Permission stored for a function
		// registered without WithPermission/WithAllowAll. Both mean the policy
		// is missing rather than explicitly declared.
		return apperr.Forbidden("insufficient permissions for unregistered function: " + fnName)
	}
	if req.AllowAll {
		return nil
	}
	// Portal customers hold sale/customer/loyalty view grants for their OWN
	// rows, which the entity routes scope to their customer id. Function RPCs
	// list through repositories without that row scoping, so a permission-gated
	// function is refused to customers unless it only touches shell resources.
	if tenant.FromContext(ctx).IsCustomer() && !customerSafeFunctionResources[strings.ToLower(strings.TrimSpace(req.Resource))] {
		return apperr.Forbidden("insufficient permissions for " + fnName)
	}
	if authz == nil {
		return apperr.Forbidden("insufficient permissions for " + fnName)
	}
	if err := authz.CheckPermission(ctx, req.Resource, req.Action); err != nil {
		return apperr.Forbidden("insufficient permissions for " + fnName)
	}
	return nil
}
