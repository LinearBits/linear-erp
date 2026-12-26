package workflow

import (
	"context"

	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const workflowPluginID = "workflow"

// checkPluginEnabled returns Forbidden unless the workflow plugin is enabled for
// the tenant in ctx; without an enablement gate it fails closed.
func (h *Handler) checkPluginEnabled(ctx context.Context) error {
	if h.pluginEnabled == nil {
		return apperr.Internal("plugin enablement is not configured", nil)
	}
	on, err := h.pluginEnabled(ctx, tenant.FromContext(ctx).TenantID, workflowPluginID)
	if err != nil {
		return err
	}
	if !on {
		return apperr.Forbidden("workflow plugin is not enabled for this tenant")
	}
	return nil
}

func (h *Handler) coreHTTP() *corehandlers.HTTP {
	h.coreHTTPOnce.Do(func() {
		svc := h.coreService()
		var ts platformhttp.TenantSecuritySource
		if h.tenantSecurity.TenantSecurity != nil {
			ts = h.tenantSecurity.TenantSecurity
		}
		var companyAccess func(ctx context.Context, userID, companyID, tenantID string) (bool, error)
		if h.tenantSecurity.CompanyAccess != nil {
			companyAccess = h.tenantSecurity.CompanyAccess.CheckUserCompanyAccess
		}
		h.coreHTTPCached = corehandlers.NewHTTP(corehandlers.HTTPDeps{
			Svc:                 svc,
			JWT:                 h.JWT,
			CORSOrigins:         h.CORSOrigins,
			VerifyTenant:        verifyTenant,
			ScopeTriggerRequest: scopeTriggerRequest,
			RespondErr:          respondAPIError,
			MapError:            workflowrepo.MapRepoError,
			ErrNotFound:         errNotFound,
			Guard:               h.guard,
			AuthView:            h.authView,
			AuthEdit:            h.authEdit,
			DecodeJSON:          decodeJSON,
			CheckPluginEnabled:  h.checkPluginEnabled,
			TenantSecurity:      ts,
			CompanyAccess:       companyAccess,
			CheckViewByCtx: func(ctx context.Context) error {
				return authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionView)
			},
			CheckEditByCtx: func(ctx context.Context) error {
				return authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionEdit)
			},
		})
	})
	return h.coreHTTPCached
}

func (h *Handler) coreService() corehandlers.Service {
	return &coreServiceBridge{svc: h.svc()}
}
