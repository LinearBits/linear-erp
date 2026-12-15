package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func mergeExecuteParams(req executeRequest) map[string]any {
	params := req.Parameters
	if params == nil {
		params = map[string]any{}
	}
	entityType := strings.TrimSpace(req.EntityType)
	entityID := strings.TrimSpace(req.EntityID)
	if entityType != "" {
		params["entityType"] = entityType
		params["entity_type"] = entityType
	}
	if entityID != "" {
		params["entityId"] = entityID
		params["entity_id"] = entityID
	}
	if len(params) == 0 {
		return nil
	}
	return params
}

func decodeExecuteParams(r *http.Request) (map[string]any, error) {
	if r.Body == nil {
		return nil, nil
	}
	const maxBody = 1 << 20
	var req executeRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	if err := dec.Decode(&req); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, apperr.BadRequest("invalid execute body: " + err.Error())
	}
	return mergeExecuteParams(req), nil
}

// ExecuteDev handles POST /{tenantId}/workflows/{id}/execute/dev: the studio's
// Run button. It starts a test run of the saved draft (mode=test), whether or
// not the workflow is enabled, and answers 202 with the submitted execution;
// the client follows it with GET /executions/{id} and may cancel it. Test runs
// never appear in production run history.
func (h *HTTP) ExecuteDev(w http.ResponseWriter, r *http.Request) {
	h.startRun(w, r, "execute_dev", h.deps.Svc.ExecuteTestAsync)
}

// Execute handles POST /{tenantId}/workflows/{id}/execute: a production run of
// an enabled workflow. An Idempotency-Key header (or parameters._idempotency_key)
// makes the start idempotent: a second request with the same key answers 409
// naming the execution that holds it.
func (h *HTTP) Execute(w http.ResponseWriter, r *http.Request) {
	h.startRun(w, r, "execute", h.deps.Svc.ExecuteAsync)
}

func (h *HTTP) startRun(
	w http.ResponseWriter, r *http.Request, logAction string,
	start func(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error),
) {
	logging.SetRequestLogTarget(r.Context(), "workflow", logAction)
	if !h.allowWorkflow(w, r, plugincaps.ActionManage) {
		return
	}
	params, err := decodeExecuteParams(r)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	workflowID := chi.URLParam(r, "id")
	key, err := manualIdempotencyKey(r.Header, params, workflowID)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// The parameter is reserved for the key the server derived: a value of
	// another type, or an empty one, is never passed on as a run parameter.
	delete(params, wftypes.IdempotencyParam)
	if key != "" {
		if params == nil {
			params = map[string]any{}
		}
		params[wftypes.IdempotencyParam] = key
	}
	exec, err := start(r.Context(), workflowID, params)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusAccepted, exec)
}

// ListExecutions handles GET /{tenantId}/executions: one page of run history,
// newest first. Query: page, size (max 200), workflowId, status, mode,
// includeTest=1, entityType (+ entityId) for the runs about an ERP record,
// trigger for the runs of the workflows that start on it, and
// cursor (meta.nextCursor of the previous page) for keyset paging. Filters are
// applied before paging and meta.total counts the matching runs (up to
// 10,000); a cursor page is not counted and reports -1. Test runs are left out
// unless includeTest=1 or mode=test.
func (h *HTTP) ListExecutions(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "list_executions")
	if !h.allowWorkflow(w, r, plugincaps.ActionView) {
		return
	}
	query := r.URL.Query()
	page, size := workflowListWindow(query.Get("page"), query.Get("size"))
	filter := wftypes.ExecutionListFilter{
		WorkflowID:  strings.TrimSpace(query.Get("workflowId")),
		Status:      strings.ToLower(strings.TrimSpace(query.Get("status"))),
		Mode:        strings.ToLower(strings.TrimSpace(query.Get("mode"))),
		IncludeTest: query.Get("includeTest") == "1",
		EntityType:  strings.TrimSpace(query.Get("entityType")),
		EntityID:    strings.TrimSpace(query.Get("entityId")),
		Trigger:     strings.TrimSpace(query.Get("trigger")),
		Page:        page,
		Size:        size,
	}
	if filter.Mode != "" && !slices.Contains(wftypes.ExecutionModes, filter.Mode) {
		platformhttp.RespondError(w, r, apperr.BadRequest("mode must be one of "+strings.Join(wftypes.ExecutionModes, ", ")))
		return
	}
	if filter.EntityID != "" && filter.EntityType == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("entityId needs entityType"))
		return
	}
	if raw := strings.TrimSpace(query.Get("cursor")); raw != "" {
		after, ok := decodeExecutionCursor(raw)
		if !ok {
			platformhttp.RespondError(w, r, apperr.BadRequest("cursor is not one this list returned"))
			return
		}
		filter.After = after
	}
	result, err := h.deps.Svc.ListExecutions(r.Context(), filter)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if result.Executions == nil {
		result.Executions = []wftypes.WorkflowExecution{}
	}
	meta := wftypes.ListExecutionsMeta{Total: result.Total, Page: page, Size: size}
	if result.Next != nil {
		meta.NextCursor = encodeExecutionCursor(*result.Next)
	}
	platformhttp.RespondJSON(w, http.StatusOK, wftypes.ListExecutionsResponse{Executions: result.Executions, Meta: meta})
}

// encodeExecutionCursor writes a list position as an opaque cursor.
func encodeExecutionCursor(p wftypes.ExecutionPosition) string {
	return base64.RawURLEncoding.EncodeToString([]byte(p.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + p.ID))
}

// decodeExecutionCursor reads a cursor encodeExecutionCursor wrote.
func decodeExecutionCursor(raw string) (*wftypes.ExecutionPosition, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, false
	}
	at, id, found := strings.Cut(string(decoded), "|")
	if !found || id == "" {
		return nil, false
	}
	createdAt, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, false
	}
	return &wftypes.ExecutionPosition{CreatedAt: createdAt, ID: id}, true
}

// PreviewSchedule handles POST /{tenantId}/workflows/schedule/preview: the
// next run times of a cron expression in a timezone, evaluated by the parser
// the scheduler runs. An expression the scheduler would reject answers 422.
func (h *HTTP) PreviewSchedule(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "preview_schedule")
	if !h.allowWorkflow(w, r, plugincaps.ActionView) {
		return
	}
	var req wftypes.SchedulePreviewRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	preview, err := h.deps.Svc.PreviewSchedule(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, preview)
}

// GetWorkflowSchedule handles GET /{tenantId}/workflows/{id}/schedule: the
// workflow's live schedule with its last and next run time.
func (h *HTTP) GetWorkflowSchedule(w http.ResponseWriter, r *http.Request) {
	h.respondByID(w, r, "get_schedule", plugincaps.ActionView, http.StatusOK, resourceSchedule, func(id string) (any, error) {
		return h.deps.Svc.GetWorkflowSchedule(r.Context(), id)
	})
}

// GetExecution handles GET /{tenantId}/executions/{id}.
func (h *HTTP) GetExecution(w http.ResponseWriter, r *http.Request) {
	h.respondByID(w, r, "get_execution", plugincaps.ActionView, http.StatusOK, resourceExecution, func(id string) (any, error) {
		return h.deps.Svc.GetExecution(r.Context(), id)
	})
}

// RetryExecution handles POST /{tenantId}/executions/{id}/retry. The body is
// optional: {"from": "start" | "failed"} chooses where the retry begins.
func (h *HTTP) RetryExecution(w http.ResponseWriter, r *http.Request) {
	h.respondByID(w, r, "retry_execution", plugincaps.ActionManage, http.StatusAccepted, resourceExecution, func(id string) (any, error) {
		var req wftypes.RetryExecutionRequest
		if err := platformhttp.DecodeOptionalJSON(r, &req); err != nil {
			return nil, err
		}
		return h.deps.Svc.RetryExecution(r.Context(), id, req)
	})
}

// CancelExecution handles POST /{tenantId}/executions/{id}/cancel.
func (h *HTTP) CancelExecution(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "cancel_execution")
	if !h.allowWorkflow(w, r, plugincaps.ActionManage) {
		return
	}
	cancelled, err := h.deps.Svc.CancelExecution(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resourceExecution)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"cancelled": cancelled})
}

// RunNode handles POST /{tenantId}/workflows/{id}/run-node.
// Canonical NDV execute-step on a persisted workflow (nodeId required).
// Playground / unsaved graphs use POST /workflows/execute-node instead.
// Trigger test runs use run-from-node on the client (not this endpoint).
func (h *HTTP) RunNode(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "run_node")
	if !h.allowWorkflow(w, r, plugincaps.ActionManage) {
		return
	}
	var req wftypes.RunNodeRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.NodeType != "" {
		ne, err := h.deps.Svc.ExecuteNodeByType(r.Context(), req.NodeType, req.Inputs)
		if err != nil {
			h.deps.RespondErr(w, r, err)
			return
		}
		if ne == nil {
			platformhttp.RespondError(w, r, apperr.Internal("node execution returned nil result", nil))
			return
		}
		platformhttp.RespondJSON(w, http.StatusOK, wftypes.RunNodeResponse{NodeExecution: *ne})
		return
	}
	if req.NodeID == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("nodeId or nodeType is required"))
		return
	}
	ne, err := h.deps.Svc.RunNode(r.Context(), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	if ne == nil {
		platformhttp.RespondError(w, r, apperr.Internal("node execution returned nil result", nil))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, wftypes.RunNodeResponse{NodeExecution: *ne})
}

// isSafeWorkflowHeader checks whether a header name produced by a workflow
// http-response node is safe to forward to the HTTP client.
//
// Rules:
//  1. The name must be a valid HTTP token (no CRLF, colons, or control chars).
//  2. Security-sensitive headers that could be exploited for session hijacking,
//     CSP bypass, or cache poisoning are blocked.
var blockedWorkflowHeaders = map[string]bool{
	"Set-Cookie":                       true,
	"Content-Security-Policy":          true,
	"Strict-Transport-Security":        true,
	"X-Frame-Options":                  true,
	"X-Content-Type-Options":           true,
	"Access-Control-Allow-Origin":      true,
	"Access-Control-Allow-Credentials": true,
	"Access-Control-Allow-Headers":     true,
	"Access-Control-Allow-Methods":     true,
	"Access-Control-Expose-Headers":    true,
	"Access-Control-Max-Age":           true,
}

func isSafeWorkflowHeader(name string) bool {
	if name == "" {
		return false
	}
	// Reject any name that contains CRLF, NUL, or colon — these are the chars
	// that make header injection possible (RFC 7230 §3.2).
	for _, c := range name {
		if c == '\r' || c == '\n' || c == '\x00' || c == ':' {
			return false
		}
	}
	// Canonicalize the name so map look-ups are case-insensitive.
	canonical := textproto.CanonicalMIMEHeaderKey(name)
	return !blockedWorkflowHeaders[canonical]
}
