package workflow

import (
	"net/http"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func (h *Handler) logicHTTP() *workflowlogic.LogicHTTP {
	h.logicHTTPOnce.Do(func() {
		h.logicHTTPCached = workflowlogic.NewLogicHTTP(workflowlogic.LogicHTTPDeps{
			Svc:                    &logicServiceAdapter{svc: h.svc()},
			VerifyTenant:           verifyTenant,
			CheckLogicView:         checkLogicView,
			CheckLogicEdit:         checkLogicEdit,
			CheckLogicPublish:      checkLogicPublish,
			CheckPlatformLogicRead: checkPlatformLogicRead,
			OnlyATable:             func(logicKey string) bool { return !catalogUsesGraph(logicKey) },
			RespondErr:             respondAPIError,
			DecodeJSON: func(r *http.Request, v any) error {
				return platformhttp.DecodeJSON(r, v)
			},
			ErrNotFound: errNotFound,
		})
	})
	return h.logicHTTPCached
}
