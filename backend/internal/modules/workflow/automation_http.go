package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetAutomationCatalog handles GET /tenants/{tenantId}/catalog.
// Returns the live, tenant-scoped, module-aware catalog driving the Workflow
// Designer, Logic Studio, pickers, and validation.
func (h *Handler) GetAutomationCatalog(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "automation_catalog")
	if err := h.guard(r, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	catalog, err := h.svc().AutomationCatalog(r.Context())
	if err != nil {
		respondAPIError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, catalog)
}

// GetRecordFields handles GET /tenants/{tenantId}/record-fields/{entityType}.
func (h *Handler) GetRecordFields(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "record_fields")
	if err := h.guard(r, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	fields, err := h.svc().RecordFields(r.Context(), chi.URLParam(r, "entityType"))
	if err != nil {
		if errors.Is(err, errNotFound) {
			err = apperr.NotFoundMsg("record type not found")
		}
		respondAPIError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"fields": fields})
}

// GetDependencies handles GET /tenants/{tenantId}/dependencies?kind=...&id=...
func (h *Handler) GetDependencies(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "dependencies")
	if err := h.guard(r, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if kind == "" || id == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("kind and id query parameters are required"))
		return
	}
	switch kind {
	case "rule", "decision_table", "edge_function", "entity", "module":
	default:
		platformhttp.RespondError(w, r, apperr.BadRequest("kind must be rule, decision_table, edge_function, entity, or module"))
		return
	}
	impact, err := h.svc().FindDependencies(r.Context(), kind, id)
	if err != nil {
		respondAPIError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, impact)
}

// GetWorkflowDependencies handles GET /tenants/{tenantId}/workflows/{id}/dependencies.
func (h *Handler) GetWorkflowDependencies(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "workflow_dependencies")
	if err := h.guard(r, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	deps, err := h.svc().WorkflowDependencies(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		respondAPIError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, deps)
}

type publishWorkflowRequest struct {
	ChangeSummary string `json:"changeSummary"`
	// Version is the updatedAt of the draft the caller looked at. Another one
	// that was saved since is not published in its place.
	Version *time.Time `json:"version"`
}

// PublishWorkflow handles POST /tenants/{tenantId}/workflows/{id}/publish.
func (h *Handler) PublishWorkflow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "publish_workflow")
	if err := h.guard(r, plugincaps.ActionEdit); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req publishWorkflowRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := platformhttp.DecodeJSON(r, &req); err != nil {
			platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
			return
		}
	}
	res, err := h.svc().PublishWorkflow(r.Context(), chi.URLParam(r, "id"), strings.TrimSpace(req.ChangeSummary), req.Version)
	if err != nil {
		respondAPIError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, res)
}

// StreamAutomationChanges handles GET /tenants/{tenantId}/events/stream (SSE).
// It delivers real-time change events scoped strictly to the caller's tenant
// (and company when present) so open Workflow Designer, Logic Studio, and Edge
// Functions tabs refresh immediately when anything is published or toggled.
func (h *Handler) StreamAutomationChanges(w http.ResponseWriter, r *http.Request) {
	err := h.guard(r, plugincaps.ActionView)
	if err != nil && verifyTenant(r) == nil {
		// The pages of the rules are open to whoever may see only those.
		err = checkLogicView(r.Context())
	}
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("streaming unsupported"))
		return
	}
	scope := tenant.FromContext(r.Context())
	if strings.TrimSpace(scope.TenantID) == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("tenant scope required"))
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := make(chan changenotify.Event, 32)
	unsub := changenotify.Subscribe(func(ev changenotify.Event) {
		if ev.TenantID != "" && ev.TenantID != scope.TenantID {
			return
		}
		if ev.CompanyID != "" && scope.CompanyID != "" && ev.CompanyID != scope.CompanyID {
			return
		}
		select {
		case ch <- ev:
		default:
			// Drop overflow on slow clients; clients re-sync on reconnect/focus.
		}
	})
	defer unsub()

	_, _ = fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case ev := <-ch:
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "event: change\ndata: %s\n\n", data)
			flusher.Flush()
		}
	}
}
