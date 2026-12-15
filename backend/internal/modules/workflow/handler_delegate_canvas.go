package workflow

import (
	"net/http"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (h *Handler) canvasHTTP() *workflowcanvas.CanvasHTTP {
	h.canvasHTTPOnce.Do(func() {
		h.canvasHTTPCached = workflowcanvas.NewCanvasHTTP(workflowcanvas.CanvasHTTPDeps{
			Svc: canvasServiceAdapter{h.svc()},
			Guard: func(r *http.Request, action string) error {
				return h.guard(r, action)
			},
			VerifyTenant: verifyTenant,
			CheckViewPermission: func(r *http.Request) error {
				return authorizationPort().CheckPermission(r.Context(), resource, plugincaps.ActionView)
			},
			RespondErr:  respondAPIError,
			ErrNotFound: errNotFound,
		})
	})
	return h.canvasHTTPCached
}

// Ensure canvasServiceAdapter satisfies canvas.CanvasService at compile time.
var _ workflowcanvas.CanvasService = canvasServiceAdapter{}
