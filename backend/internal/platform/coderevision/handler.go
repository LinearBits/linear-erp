package coderevision

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Handler exposes revision list/get, submit, approve, reject, and live restore.
type Handler struct {
	store *Store
	audit *AuditWriter
}

// NewHandler wires the revision store and audit writer. A nil audit writer
// degrades to a no-op NullWriter (intended for tests only); in that case a
// one-time warning is emitted so a misconfigured prod build is visible rather
// than silently auditing nowhere on this compliance-critical path.
func NewHandler(pool db.Pool, auditWriter audit.Writer, txMgr db.TxManager) *Handler {
	if auditWriter == nil {
		logging.InfraEvent(
			logging.RootContext("platform", "coderevision"),
			slog.LevelWarn,
			"coderevision.audit_writer_missing",
			slog.String(logging.FieldFailureLocation, "coderevision.NewHandler"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("resource", "approval"),
			slog.String("impact", "audits_unlogged"),
			slog.String("recommendation", "Configure an audit writer to ensure compliance events are persisted"),
		)
	}
	return &Handler{store: NewStore(pool, txMgr), audit: NewAuditWriter(auditWriter)}
}

func (h *Handler) Mount(r chi.Router) {
	r.Use(platformOperatorOnly)
	r.Get("/pending", h.ListPending)
	r.Get("/{resourceType}/{resourceId}/revisions", h.ListRevisions)
	r.Get("/revisions/{id}", h.GetRevision)
	r.Post("/{resourceType}/{resourceId}/submit", h.Submit)
	r.Post("/revisions/{id}/approve", h.Approve)
	r.Post("/revisions/{id}/reject", h.Reject)
	r.Post("/revisions/{id}/request-live-restore", h.RequestLiveRestore)
}

// platformOperatorOnly keeps tenant users off these routes. Each kind of
// revision belongs to a module (workflows, logic rules, plugin settings,
// feature flags, templates) whose own routes validate what is submitted, apply
// what is approved and hide what a reader may not see. These routes do none of
// that: they store any content as a pending revision and publish it as it is
// (production executes a logic rule's published revision), and they return a
// plugin's stored credentials and a private workflow's graph unmasked.
func platformOperatorOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !tenant.FromContext(r.Context()).IsSuperAdmin() {
			platformhttp.RespondError(w, r, apperr.Forbidden("revisions are read and managed through the module that owns the resource"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// WithAuthz injects the AuthorizationPort used to gate this handler's
// endpoints, propagating it to the underlying store as well.
func (h *Handler) WithAuthz(authz plugincaps.AuthorizationPort) *Handler {
	h.store.WithAuthz(authz)
	return h
}

func (h *Handler) ListPending(w http.ResponseWriter, r *http.Request) {
	if err := checkViewPermission(r.Context(), h.store.authorizationPort()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	resourceType := r.URL.Query().Get("resourceType")
	revisions, err := h.store.ListPending(r.Context(), resourceType, 50)
	if err != nil {
		logging.LogInfraFailure(r.Context(), "coderevision.handler.list_pending_failed", "coderevision.Handler.ListPending", "list_pending", err)
		platformhttp.RespondError(w, r, err)
		return
	}
	if revisions == nil {
		revisions = []Revision{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"revisions": revisions})
}

func (h *Handler) ListRevisions(w http.ResponseWriter, r *http.Request) {
	if err := checkViewPermission(r.Context(), h.store.authorizationPort()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	resourceType := chi.URLParam(r, "resourceType")
	resourceID := chi.URLParam(r, "resourceId")
	revisions, err := h.store.List(r.Context(), resourceType, resourceID, 50)
	if err != nil {
		logging.LogInfraFailure(r.Context(), "coderevision.handler.list_failed", "coderevision.Handler.ListRevisions", "list", err)
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"revisions": revisions})
}

func (h *Handler) GetRevision(w http.ResponseWriter, r *http.Request) {
	if err := checkViewPermission(r.Context(), h.store.authorizationPort()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	id := chi.URLParam(r, "id")
	rev, err := h.store.GetScoped(r.Context(), id)
	if err != nil {
		logging.LogInfraFailure(r.Context(), "coderevision.handler.get_failed", "coderevision.Handler.GetRevision", "get", err)
		platformhttp.RespondError(w, r, apperr.NotFound("Revision", id))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, rev)
}

type contentRequest struct {
	Content       json.RawMessage `json:"content"`
	ChangeSummary string          `json:"changeSummary"`
}

func (h *Handler) Submit(w http.ResponseWriter, r *http.Request) {
	resourceType := chi.URLParam(r, "resourceType")
	resourceID := chi.URLParam(r, "resourceId")
	var req contentRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if len(req.Content) == 0 {
		platformhttp.RespondError(w, r, apperr.BadRequest("content is required"))
		return
	}
	var content any
	if err := json.Unmarshal(req.Content, &content); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid content JSON"))
		return
	}
	rev, err := h.store.SubmitForApproval(r.Context(), resourceType, resourceID, content, req.ChangeSummary)
	if err != nil {
		logging.LogInfraFailure(r.Context(), "coderevision.handler.submit_failed", "coderevision.Handler.Submit", "submit", err)
		platformhttp.RespondError(w, r, err)
		return
	}
	h.audit.LogSubmit(r.Context(), rev)
	platformhttp.RespondJSON(w, http.StatusCreated, rev)
}

func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rev, err := h.store.Approve(r.Context(), id)
	if err != nil {
		logging.LogInfraFailure(r.Context(), "coderevision.handler.approve_failed", "coderevision.Handler.Approve", "approve", err)
		platformhttp.RespondError(w, r, err)
		return
	}
	h.audit.LogApprove(r.Context(), rev)
	platformhttp.RespondJSON(w, http.StatusOK, rev)
}

type rejectRequest struct {
	Reason string `json:"reason"`
}

func (h *Handler) Reject(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req rejectRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	rev, err := h.store.Reject(r.Context(), id, req.Reason)
	if err != nil {
		logging.LogInfraFailure(r.Context(), "coderevision.handler.reject_failed", "coderevision.Handler.Reject", "reject", err)
		platformhttp.RespondError(w, r, err)
		return
	}
	h.audit.LogReject(r.Context(), rev)
	platformhttp.RespondJSON(w, http.StatusOK, rev)
}

func (h *Handler) RequestLiveRestore(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req contentRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	rev, err := h.store.RequestLiveRestore(r.Context(), id, req.ChangeSummary)
	if err != nil {
		logging.LogInfraFailure(r.Context(), "coderevision.handler.live_restore_failed", "coderevision.Handler.RequestLiveRestore", "request_live_restore", err)
		platformhttp.RespondError(w, r, err)
		return
	}
	h.audit.LogLiveRestoreRequest(r.Context(), rev, id)
	platformhttp.RespondJSON(w, http.StatusCreated, rev)
}
