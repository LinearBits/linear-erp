package workflow

import (
	"net/http"

	revisionshandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/revisions"
)

type revisionsHTTPHandler func(*revisionshandlers.HTTP, http.ResponseWriter, *http.Request)

func (h *Handler) forwardRevisionsHTTP(w http.ResponseWriter, r *http.Request, fn revisionsHTTPHandler) {
	fn(h.revisionsHTTP(), w, r)
}

func (h *Handler) SubmitLogicForApproval(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).SubmitLogicForApproval)
}

func (h *Handler) ApproveLogicRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).ApproveLogicRevision)
}

func (h *Handler) WithdrawLogicRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).WithdrawLogicRevision)
}

func (h *Handler) RejectLogicRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RejectLogicRevision)
}

func (h *Handler) RestoreLogicDraftRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RestoreLogicDraftRevision)
}

func (h *Handler) RequestLogicLiveRestore(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RequestLogicLiveRestore)
}

func (h *Handler) ListPendingLogicRevisions(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).ListPendingLogicRevisions)
}

func (h *Handler) SubmitWorkflowForApproval(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).SubmitWorkflowForApproval)
}

func (h *Handler) ApproveWorkflowRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).ApproveWorkflowRevision)
}

func (h *Handler) RejectWorkflowRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RejectWorkflowRevision)
}

func (h *Handler) WithdrawWorkflowRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).WithdrawWorkflowRevision)
}

func (h *Handler) RestoreWorkflowDraftRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RestoreWorkflowDraftRevision)
}

func (h *Handler) RequestWorkflowLiveRestore(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RequestWorkflowLiveRestore)
}

func (h *Handler) ListFeatureFlagRevisions(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).ListFeatureFlagRevisions)
}

func (h *Handler) SubmitFeatureFlagBundle(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).SubmitFeatureFlagBundle)
}

func (h *Handler) ApproveFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).ApproveFeatureFlagRevision)
}

func (h *Handler) RejectFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RejectFeatureFlagRevision)
}

func (h *Handler) RequestFeatureFlagLiveRestore(w http.ResponseWriter, r *http.Request) {
	h.forwardRevisionsHTTP(w, r, (*revisionshandlers.HTTP).RequestFeatureFlagLiveRestore)
}
