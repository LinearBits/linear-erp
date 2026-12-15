package workflow

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
)

type coreHTTPHandler func(*corehandlers.HTTP, http.ResponseWriter, *http.Request)

func (h *Handler) forwardCoreHTTP(w http.ResponseWriter, r *http.Request, fn coreHTTPHandler) {
	fn(h.coreHTTP(), w, r)
}

func (h *Handler) ListWorkflows(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).ListWorkflows)
}

func (h *Handler) CreateWorkflow(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).CreateWorkflow)
}

func (h *Handler) GetWorkflow(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).GetWorkflow)
}

func (h *Handler) UpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).UpdateWorkflow)
}

func (h *Handler) DeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).DeleteWorkflow)
}

func (h *Handler) SetEnabled(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).SetEnabled)
}

func (h *Handler) ExecuteDev(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).ExecuteDev)
}

func (h *Handler) Execute(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).Execute)
}

func (h *Handler) PreviewSchedule(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).PreviewSchedule)
}

func (h *Handler) GetWorkflowSchedule(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).GetWorkflowSchedule)
}

func (h *Handler) TriggerHTTP(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).TriggerHTTP)
}

func (h *Handler) ListExecutions(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).ListExecutions)
}

func (h *Handler) GetExecution(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).GetExecution)
}

func (h *Handler) CancelExecution(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).CancelExecution)
}

func (h *Handler) RetryExecution(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).RetryExecution)
}

func (h *Handler) PreviewExpression(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).PreviewExpression)
}

func (h *Handler) ListExpressionFunctions(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).ListExpressionFunctions)
}

func (h *Handler) ExecuteNode(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).ExecuteNode)
}

func (h *Handler) RunNode(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).RunNode)
}

func (h *Handler) TriggerWorkflowTest(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).TriggerWorkflowTest)
}

func (h *Handler) GetEndpointTrigger(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).GetEndpointTrigger)
}

func (h *Handler) RotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).RotateWebhookSecret)
}

// MountPublic registers every unauthenticated workflow route: the HTTP
// webhook, the share-link reader and the studio WebSocket.
func (h *Handler) MountPublic(r chi.Router) {
	h.Routes.MountPublic(r, h)
}

func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	h.forwardCoreHTTP(w, r, (*corehandlers.HTTP).ServeWS)
}

func (h *Handler) ListPlatformFeatureFlagRevisions(w http.ResponseWriter, r *http.Request) {
	h.revisionsHTTP().ListPlatformFeatureFlagRevisions(w, r)
}

func (h *Handler) SubmitPlatformFeatureFlagBundle(w http.ResponseWriter, r *http.Request) {
	h.revisionsHTTP().SubmitPlatformFeatureFlagBundle(w, r)
}

func (h *Handler) ApprovePlatformFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.revisionsHTTP().ApprovePlatformFeatureFlagRevision(w, r)
}

func (h *Handler) RejectPlatformFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.revisionsHTTP().RejectPlatformFeatureFlagRevision(w, r)
}

func (h *Handler) RequestPlatformFeatureFlagLiveRestore(w http.ResponseWriter, r *http.Request) {
	h.revisionsHTTP().RequestPlatformFeatureFlagLiveRestore(w, r)
}
