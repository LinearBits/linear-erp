package service

import (
	"context"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const logicResource = "workflowlogic"

// authz holds the injected AuthorizationPort used by every check* helper
// below (see logic/platform/permissions.go for the rationale: these helpers
// are called from many unrelated sites with no natural object to carry a
// per-request port through).
var authz atomic.Pointer[plugincaps.AuthorizationPort]

// SetAuthorizationPort injects the AuthorizationPort used by this package's
// permission checks. The composition root calls this once per host.
func SetAuthorizationPort(p plugincaps.AuthorizationPort) {
	authz.Store(&p)
}

func port() plugincaps.AuthorizationPort {
	return *authz.Load()
}

func checkLogicPlatform(ctx context.Context) error {
	return port().CheckPermission(ctx, logicResource, plugincaps.ActionPlatform)
}

// checkPlatformLogicWrite guards the platform logic templates every tenant
// inherits. Platform templates are global rows, so a tenant-level edit grant
// (which tenant and company admins hold) must not reach them: only platform
// operators (workflowlogic.platform) may write.
func checkPlatformLogicWrite(ctx context.Context) error {
	return checkLogicPlatform(ctx)
}

const workflowResource = "workflowtemplates"

// checkPlatformWorkflowWrite guards the global platform workflow templates
// (distinct from logic templates); like logic templates it needs a
// platform-level grant, never a tenant edit grant.
func checkPlatformWorkflowWrite(ctx context.Context) error {
	return port().CheckPermission(ctx, workflowResource, plugincaps.ActionPlatform)
}

// checkPlatformTemplateWrite applies the write check of a platform template
// resource type (coderevision.ResourcePlatform*Template).
func checkPlatformTemplateWrite(ctx context.Context, resourceType string) error {
	if resourceType == coderevision.ResourcePlatformWorkflowTemplate {
		return checkPlatformWorkflowWrite(ctx)
	}
	return checkPlatformLogicWrite(ctx)
}

// checkPlatformWorkflowRead checks read access for workflow templates.
// It accepts either a platform-level role on workflowtemplates or a platform-level
// role on workflowlogic (platform admins can read both resource types).
func checkPlatformWorkflowRead(ctx context.Context) error {
	if err := port().CheckPermission(ctx, workflowResource, plugincaps.ActionPlatform); err == nil {
		return nil
	}
	return checkLogicPlatform(ctx)
}

func (ts *TemplateService) catalogLookup(logicKey string) string {
	if ts.catalog == nil {
		return ""
	}
	return ts.catalog(logicKey)
}
