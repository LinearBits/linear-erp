package revisions

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// revisionActionRequest is the optional body of a revision action: a reason
// for reject and withdraw, a change summary for submit and live restore.
type revisionActionRequest struct {
	Reason        string `json:"reason"`
	ChangeSummary string `json:"changeSummary"`
}

// revisionAction is one revision endpoint: who may call it, the status of a
// success and what a not-found refers to.
type revisionAction struct {
	allow    func(context.Context) error
	status   int
	resource string
}

// withAction runs a revision endpoint whose body is optional and writes what
// run returns.
func withAction[T any](h *HTTP, w http.ResponseWriter, r *http.Request, a revisionAction, run func(ctx context.Context, req revisionActionRequest) (T, error)) {
	if !h.guardRevision(w, r, a.allow) {
		return
	}
	var req revisionActionRequest
	if err := platformhttp.DecodeOptionalJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	out, err := run(r.Context(), req)
	if err != nil {
		h.fail(w, r, err, a.resource)
		return
	}
	platformhttp.RespondJSON(w, a.status, out)
}

// SubmitLogicForApproval handles POST /{tenantId}/logic/{logicKey}/submit. A
// rule that fails its publish checks is a 422 whose error details carry the
// validation report, as on publish.
func (h *HTTP) SubmitLogicForApproval(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.deps.CheckLogicPublish, http.StatusCreated, resourceRule},
		func(ctx context.Context, req revisionActionRequest) (map[string]*coderevision.Revision, error) {
			rev, err := h.deps.Svc.SubmitLogicForApproval(ctx, chi.URLParam(r, "logicKey"), req.ChangeSummary)
			return map[string]*coderevision.Revision{"revision": rev}, err
		})
}

// ApproveLogicRevision handles POST /{tenantId}/logic/{logicKey}/revisions/{revisionId}/approve.
func (h *HTTP) ApproveLogicRevision(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.deps.CheckLogicApprove, http.StatusOK, resourceLogicRevision},
		func(ctx context.Context, _ revisionActionRequest) (any, error) {
			return h.deps.Svc.ApproveLogicRevision(ctx, chi.URLParam(r, "logicKey"), chi.URLParam(r, "revisionId"))
		})
}

// RejectLogicRevision handles POST /{tenantId}/logic/{logicKey}/revisions/{revisionId}/reject.
func (h *HTTP) RejectLogicRevision(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.deps.CheckLogicApprove, http.StatusOK, resourceLogicRevision},
		func(ctx context.Context, req revisionActionRequest) (*coderevision.Revision, error) {
			return h.deps.Svc.RejectLogicRevision(ctx, chi.URLParam(r, "logicKey"), chi.URLParam(r, "revisionId"), req.Reason)
		})
}

// WithdrawLogicRevision handles POST /{tenantId}/logic/{logicKey}/revisions/{revisionId}/withdraw.
// The submitter takes back their own pending change; no approve permission needed.
func (h *HTTP) WithdrawLogicRevision(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.deps.CheckLogicPublish, http.StatusOK, resourceLogicRevision},
		func(ctx context.Context, req revisionActionRequest) (*coderevision.Revision, error) {
			return h.deps.Svc.WithdrawLogicRevision(ctx, chi.URLParam(r, "logicKey"), chi.URLParam(r, "revisionId"), req.Reason)
		})
}

// RestoreLogicDraftRevision handles POST /{tenantId}/logic/{logicKey}/revisions/{revisionId}/restore-draft.
func (h *HTTP) RestoreLogicDraftRevision(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.deps.CheckLogicEdit, http.StatusOK, resourceLogicRevision},
		func(ctx context.Context, _ revisionActionRequest) (any, error) {
			return h.deps.Svc.RollbackLogic(ctx, chi.URLParam(r, "logicKey"), chi.URLParam(r, "revisionId"))
		})
}

// RequestLogicLiveRestore handles POST /{tenantId}/logic/{logicKey}/revisions/{revisionId}/request-live-restore.
func (h *HTTP) RequestLogicLiveRestore(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.deps.CheckLogicPublish, http.StatusCreated, resourceLogicRevision},
		func(ctx context.Context, req revisionActionRequest) (*coderevision.Revision, error) {
			return h.deps.Svc.RequestLogicLiveRestore(ctx, chi.URLParam(r, "logicKey"), chi.URLParam(r, "revisionId"), req.ChangeSummary)
		})
}

// ListPendingLogicRevisions handles GET /{tenantId}/logic/revisions/pending.
func (h *HTTP) ListPendingLogicRevisions(w http.ResponseWriter, r *http.Request) {
	if !h.guardRevision(w, r, h.deps.CheckLogicView) {
		return
	}
	revisions, err := h.deps.Svc.ListPendingLogicRevisions(r.Context())
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"revisions": revisionsOrEmpty(revisions)})
}

// workflowChange guards the revision endpoints of a workflow: each of them
// ends in the workflow's steps being rewritten (or, for reject, reads the
// submitted steps), so the caller needs the workflow edit permission a save
// needs, on top of the publish or approve right of the revision itself.
func (h *HTTP) workflowChange(revision func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		if h.deps.CheckWorkflowEdit == nil {
			return apperr.Forbidden("workflow revisions are not available")
		}
		if err := h.deps.CheckWorkflowEdit(ctx); err != nil {
			return err
		}
		if revision == nil {
			return nil
		}
		return revision(ctx)
	}
}

// SubmitWorkflowForApproval handles POST /{tenantId}/workflows/{id}/submit.
func (h *HTTP) SubmitWorkflowForApproval(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.workflowChange(h.deps.CheckLogicPublish), http.StatusCreated, resourceWorkflow},
		func(ctx context.Context, req revisionActionRequest) (*coderevision.Revision, error) {
			return h.deps.Svc.SubmitWorkflowForApproval(ctx, chi.URLParam(r, "id"), req.ChangeSummary)
		})
}

// ApproveWorkflowRevision handles POST /{tenantId}/workflows/{id}/revisions/{revisionId}/approve.
func (h *HTTP) ApproveWorkflowRevision(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.workflowChange(h.deps.CheckLogicApprove), http.StatusOK, resourceWorkflowRevision},
		func(ctx context.Context, _ revisionActionRequest) (any, error) {
			return h.deps.Svc.ApproveWorkflowRevision(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"))
		})
}

// RejectWorkflowRevision handles POST /{tenantId}/workflows/{id}/revisions/{revisionId}/reject.
func (h *HTTP) RejectWorkflowRevision(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.workflowChange(h.deps.CheckLogicApprove), http.StatusOK, resourceWorkflowRevision},
		func(ctx context.Context, req revisionActionRequest) (*coderevision.Revision, error) {
			return h.deps.Svc.RejectWorkflowRevision(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), req.Reason)
		})
}

// WithdrawWorkflowRevision handles POST /{tenantId}/workflows/{id}/revisions/{revisionId}/withdraw.
// The submitter takes back their own pending version; no approve permission needed.
func (h *HTTP) WithdrawWorkflowRevision(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.workflowChange(h.deps.CheckLogicPublish), http.StatusOK, resourceWorkflowRevision},
		func(ctx context.Context, req revisionActionRequest) (*coderevision.Revision, error) {
			return h.deps.Svc.WithdrawWorkflowRevision(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), req.Reason)
		})
}

// restoreWorkflowDraftRequest is the body of a workflow restore-draft. Version
// is the updatedAt of the workflow the caller is looking at.
type restoreWorkflowDraftRequest struct {
	Version *time.Time `json:"version"`
}

// errRestoreVersionRequired rejects a restore that does not say which version
// of the workflow it replaces: without it the restore would overwrite an edit
// made in the meantime.
var errRestoreVersionRequired = apperr.BadRequest("version is required: send the updatedAt the restore is based on")

// RestoreWorkflowDraftRevision handles POST /{tenantId}/workflows/{id}/revisions/{revisionId}/restore-draft.
// It overwrites the workflow's draft with the revision, so it takes the
// permission and the version a save takes: body {"version": updatedAt}, 400
// without it, 409 naming the current version when the workflow changed since.
func (h *HTTP) RestoreWorkflowDraftRevision(w http.ResponseWriter, r *http.Request) {
	if !platformhttp.ContinueOrRespond(w, r, h.deps.VerifyTenant(r)) {
		return
	}
	if !platformhttp.ContinueOrRespond(w, r, h.deps.CheckWorkflowEdit(r.Context())) {
		return
	}
	var req restoreWorkflowDraftRequest
	if err := platformhttp.DecodeOptionalJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if req.Version == nil {
		h.deps.RespondErr(w, r, errRestoreVersionRequired)
		return
	}
	wf, err := h.deps.Svc.RollbackWorkflow(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), *req.Version)
	if err != nil {
		h.fail(w, r, err, resourceWorkflowRevision)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, wf)
}

// RequestWorkflowLiveRestore handles POST /{tenantId}/workflows/{id}/revisions/{revisionId}/request-live-restore.
func (h *HTTP) RequestWorkflowLiveRestore(w http.ResponseWriter, r *http.Request) {
	withAction(h, w, r, revisionAction{h.workflowChange(h.deps.CheckLogicPublish), http.StatusCreated, resourceWorkflowRevision},
		func(ctx context.Context, req revisionActionRequest) (*coderevision.Revision, error) {
			return h.deps.Svc.RequestWorkflowLiveRestore(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), req.ChangeSummary)
		})
}
