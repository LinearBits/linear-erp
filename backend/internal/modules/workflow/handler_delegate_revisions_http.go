package workflow

import (
	"context"
	"net/http"

	revisionshandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/revisions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (h *Handler) revisionsHTTP() *revisionshandlers.HTTP {
	h.revisionsHTTPOnce.Do(func() {
		svc := h.svc()
		var flagBundles revisionshandlers.FlagBundleService = svc.flagBundles
		h.revisionsHTTPCached = revisionshandlers.NewHTTP(revisionshandlers.HTTPDeps{
			Svc:               revisionServiceAdapter{svc: svc},
			FlagBundles:       flagBundles,
			VerifyTenant:      verifyTenant,
			CheckLogicView:    checkLogicView,
			CheckLogicEdit:    checkLogicEdit,
			CheckLogicPublish: checkLogicPublish,
			CheckLogicApprove: checkLogicApprove,
			CheckFlagWrite:    checkLogicPlatform,
			CheckWorkflowEdit: func(ctx context.Context) error {
				return authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionEdit)
			},
			RespondErr: respondAPIError,
			DecodeJSON: func(r *http.Request, v any) error {
				return platformhttp.DecodeJSON(r, v)
			},
			ErrNotFound: errNotFound,
		})
	})
	return h.revisionsHTTPCached
}
