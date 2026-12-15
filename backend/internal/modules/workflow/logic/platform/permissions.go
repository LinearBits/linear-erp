package platform

import (
	"context"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	// LogicResource is the RBAC resource for Logic Engine tenant bundles.
	LogicResource = "workflowlogic"
)

// authz holds the injected AuthorizationPort used by every Check* helper
// below; the workflow module sets it (SetAuthorizationPort) when it is
// built, before any check can run. This package-level indirection
// exists because Check* are called from many unrelated call sites that
// have no natural object to carry a per-request port through — the single
// injection point keeps platformauth.CheckPermission out of every caller.
var authz atomic.Pointer[plugincaps.AuthorizationPort]

// SetAuthorizationPort injects the AuthorizationPort used by this package's
// permission checks. The composition root calls this once per host.
func SetAuthorizationPort(port plugincaps.AuthorizationPort) {
	authz.Store(&port)
}

func port() plugincaps.AuthorizationPort {
	return *authz.Load()
}

// CheckView requires workflowlogic.view.
func CheckView(ctx context.Context) error {
	return port().CheckPermission(ctx, LogicResource, plugincaps.ActionView)
}

// CheckEdit requires workflowlogic.edit.
func CheckEdit(ctx context.Context) error {
	return port().CheckPermission(ctx, LogicResource, plugincaps.ActionEdit)
}

// CheckPublish requires workflowlogic.publish.
func CheckPublish(ctx context.Context) error {
	return port().CheckPermission(ctx, LogicResource, plugincaps.ActionPublish)
}

// CheckApprove requires workflowlogic.approve or config_revision.approve.
func CheckApprove(ctx context.Context) error {
	if err := port().CheckPermission(ctx, "config_revision", plugincaps.ActionApprove); err == nil {
		return nil
	}
	return port().CheckPermission(ctx, LogicResource, plugincaps.ActionApprove)
}

// CheckPlatform requires workflowlogic.platform.
func CheckPlatform(ctx context.Context) error {
	return port().CheckPermission(ctx, LogicResource, plugincaps.ActionPlatform)
}
