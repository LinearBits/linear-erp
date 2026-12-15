package workflow

import (
	"context"
	"net/http"

	workflowhandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TemplateHTTP exposes the three-tier template handler for route mounting.
func (h *Handler) TemplateHTTP() *workflowhandlers.TemplateHTTP {
	return h.templateHTTP()
}

func (h *Handler) templateHTTP() *workflowhandlers.TemplateHTTP {
	h.templateHTTPOnce.Do(func() {
		svc := h.svc()
		h.templateHTTPCached = workflowhandlers.NewTemplateHTTP(workflowhandlers.TemplateHTTPDeps{
			Svc:               svc,
			Repo:              svc.repo,
			CheckPlatformRead: checkPlatformTemplateRead,
			VerifyTenant:      verifyTenant,
			Guard: func(r *http.Request, action string) error {
				return h.guard(r, action)
			},
			CheckLogicView: checkLogicView,
			CheckLogicEdit: checkLogicEdit,
			CheckPermissionEdit: func(ctx context.Context) error {
				return authorizationPort().CheckPermission(ctx, logicResource, plugincaps.ActionEdit)
			},
			CheckTenantTemplateWrite: mayWriteTenantTemplates,
			RespondErr:               respondAPIError,
			DecodeJSON: func(r *http.Request, v any) error {
				return platformhttp.DecodeJSON(r, v)
			},
			GetLogicBundle: func(ctx context.Context, logicKey string) (any, error) {
				bundle, err := svc.GetLogicBundle(ctx, logicKey)
				return bundle, workflowrepo.MapRepoError(err)
			},
			ErrNotFound: errNotFound,
		})
	})
	return h.templateHTTPCached
}

// checkPlatformTemplateRead guards the platform template endpoints (list, by
// id, revisions): they return drafts and unapproved revisions, so they take a
// platform grant (workflowtemplates or workflowlogic), never a tenant's view
// right. Tenants read the platform defaults through the published overlay
// (the catalog and the tenant template lists).
func checkPlatformTemplateRead(ctx context.Context) error {
	if err := authorizationPort().CheckPermission(ctx, "workflowtemplates", plugincaps.ActionPlatform); err == nil {
		return nil
	}
	if tenant.FromContext(ctx).IsPlatformSuperUser() {
		return nil
	}
	return checkLogicPlatform(ctx)
}

// errTenantTemplateTenantAdminOnly refuses a company-level administrator.
var errTenantTemplateTenantAdminOnly = apperr.Forbidden(
	"Only a tenant administrator can change the workspace's own templates: every company that has not made its own version uses them.",
)

// mayWriteTenantTemplates is who may fork a platform template into the
// tenant's own tier. A tenant template replaces the platform default for
// every company of the tenant that has no version of its own, so it takes a
// tenant administrator (or a platform operator) who may edit rules; a company
// administrator, who edits within one company, may not.
func mayWriteTenantTemplates(ctx context.Context) error {
	if err := authorizationPort().CheckPermission(ctx, logicResource, plugincaps.ActionEdit); err != nil {
		return err
	}
	if !tenant.IsTenantAdminRole(tenant.FromContext(ctx).Role) {
		return errTenantTemplateTenantAdminOnly
	}
	return nil
}
