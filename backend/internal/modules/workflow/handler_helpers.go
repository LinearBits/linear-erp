package workflow

import (
	"context"
	"net/http"
	"sync/atomic"

	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// resource is the RBAC resource name for the workflow module.
const resource = "workflow"

// pkgAuthz holds the AuthorizationPort shared by every permission check in
// this package (Handler methods and free functions such as Service methods
// that have no request-scoped object to carry the port through). It is
// set once, from module.go, when the module is built.
var pkgAuthz atomic.Pointer[plugincaps.AuthorizationPort]

func init() {
	// Admins (workflow manage) see private workflows of every user.
	workflowrepo.SetVisibilityBypass(func(ctx context.Context) bool {
		return authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionManage) == nil
	})
}

// SetAuthorizationPort injects the AuthorizationPort used by this package's
// permission checks (Handler + Service). The composition root calls this
// once per host.
func SetAuthorizationPort(p plugincaps.AuthorizationPort) {
	pkgAuthz.Store(&p)
}

func authorizationPort() plugincaps.AuthorizationPort {
	return *pkgAuthz.Load()
}

func (h *Handler) svc() *Service {
	return h.service
}

// verifyTenant ensures the tenant path segment matches the authenticated tenant.
// Company scope continues to come from the JWT / X-Company-ID middleware.
func verifyTenant(r *http.Request) error {
	return corehandlers.VerifyTenant(r)
}

// scopeTriggerRequest makes the {tenantId} path segment of a public webhook
// trigger authoritative for tenant scope when the host/JWT did not already pin it.
func scopeTriggerRequest(r *http.Request) (*http.Request, error) {
	return corehandlers.ScopeTriggerRequest(r)
}

// guard runs the standard org-match + permission check shared by dataset routes.
func (h *Handler) guard(r *http.Request, action string) error {
	if err := verifyTenant(r); err != nil {
		return err
	}
	return authorizationPort().CheckPermission(r.Context(), resource, action)
}
