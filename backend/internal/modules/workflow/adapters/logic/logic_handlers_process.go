package logic

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func (h *LogicHTTP) guardLogic(w http.ResponseWriter, r *http.Request, allow func(context.Context) error) bool {
	if err := h.deps.VerifyTenant(r); err != nil {
		platformhttp.RespondError(w, r, err)
		return false
	}
	if allow == nil {
		return true
	}
	if err := allow(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return false
	}
	return true
}

func logicExecutionListLimit(raw string) int {
	limit := 50
	if raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	if limit <= 0 {
		return 20
	}
	if limit > 200 {
		return 200
	}
	return limit
}

// StartLogicProcess handles POST /tenants/{tenantId}/logic/{logicKey}/process/start.
func (h *LogicHTTP) StartLogicProcess(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req StartLogicProcessRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	if key := req.IdempotencyKey; key != "" {
		if len(key) > 256 {
			platformhttp.RespondError(w, r, apperr.BadRequest("idempotency_key must not exceed 256 characters"))
			return
		}
		if !idempotencyKeyRe.MatchString(key) {
			platformhttp.RespondError(w, r, apperr.BadRequest("idempotency_key must contain only alphanumeric characters, hyphens, or underscores"))
			return
		}
	}
	run, err := h.deps.Svc.StartLogicProcess(r.Context(), chi.URLParam(r, "logicKey"), req)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusAccepted, run)
}

// ProcessRunListQuery selects one page of process runs, newest first.
type ProcessRunListQuery struct {
	LogicKey string
	Status   string
	Limit    int
	Cursor   string
}

// ListScopedLogicProcessRuns handles
// GET /tenants/{tenantId}/logic-processes/runs?logicKey=&status=&limit=&cursor=.
func (h *LogicHTTP) ListScopedLogicProcessRuns(w http.ResponseWriter, r *http.Request) {
	h.listLogicProcessRuns(w, r, strings.TrimSpace(r.URL.Query().Get("logicKey")))
}

// ListLogicProcessRuns handles
// GET /tenants/{tenantId}/logic/{logicKey}/process/runs?status=&limit=&cursor=.
func (h *LogicHTTP) ListLogicProcessRuns(w http.ResponseWriter, r *http.Request) {
	h.listLogicProcessRuns(w, r, chi.URLParam(r, "logicKey"))
}

// listLogicProcessRuns answers {runs, nextCursor?}: one page of runs, newest
// first. limit defaults to 50 and is capped at 200 (a missing, unreadable or
// larger value is served with those bounds); nextCursor, when present, is the
// cursor of the next page. An unknown status or a malformed cursor is a 400.
func (h *LogicHTTP) listLogicProcessRuns(w http.ResponseWriter, r *http.Request, logicKey string) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	query := r.URL.Query()
	// A limit that is not a number falls back to the default page size.
	limit, _ := strconv.Atoi(query.Get("limit"))
	page, err := h.deps.Svc.ListLogicProcessRuns(r.Context(), ProcessRunListQuery{
		LogicKey: logicKey,
		Status:   strings.TrimSpace(query.Get("status")),
		Limit:    limit,
		Cursor:   query.Get("cursor"),
	})
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, page)
}

// GetLogicProcessRun handles GET /tenants/{tenantId}/logic-processes/{runId}.
func (h *LogicHTTP) GetLogicProcessRun(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "runId", resourceProcessRun, func(runID string) (any, error) {
		return h.deps.Svc.GetLogicProcessRun(r.Context(), runID)
	})
}

// SignalLogicProcess handles POST /tenants/{tenantId}/logic-processes/{runId}/signal.
// The body is {"signalName": string, "waitNodeId"?: string, "payload"?: object}:
// signalName is the waitSignalName of the run, waitNodeId its waitNodeId (the
// wait step the caller answers), payload the decision data merged into the
// wait step's context. The run is resumed and returned; a run that is not
// waiting for that signal, or no longer at that step, answers 409.
func (h *LogicHTTP) SignalLogicProcess(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	req, err := h.decodeSignalRequest(r)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	run, err := h.deps.Svc.SignalLogicProcess(r.Context(), chi.URLParam(r, "runId"), req)
	if err != nil {
		h.fail(w, r, err, resourceProcessRun)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, run)
}

// Field names of a signal request body.
const (
	signalNameField       = "signalName"
	signalWaitNodeIDField = "waitNodeId"
	signalPayloadField    = "payload"
)

// decodeSignalRequest reads a signal body strictly. A body carrying any other
// field (for example a flat {signal, decision}) is rejected: decoded
// leniently it would resume the run with an empty payload, i.e. no decision.
func (h *LogicHTTP) decodeSignalRequest(r *http.Request) (SignalLogicProcessRequest, error) {
	var fields map[string]json.RawMessage
	if err := h.deps.DecodeJSON(r, &fields); err != nil {
		return SignalLogicProcessRequest{}, err
	}
	var unknown []string
	for name := range fields {
		switch name {
		case signalNameField, signalWaitNodeIDField, signalPayloadField:
		default:
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return SignalLogicProcessRequest{}, apperr.BadRequest(`a signal request accepts only "signalName", "waitNodeId" and "payload"`).
			WithDetails(map[string]any{"unknownFields": unknown})
	}
	var req SignalLogicProcessRequest
	if raw, ok := fields[signalNameField]; ok {
		if err := json.Unmarshal(raw, &req.SignalName); err != nil {
			return SignalLogicProcessRequest{}, apperr.BadRequest(`"signalName" must be a string`)
		}
	}
	if strings.TrimSpace(req.SignalName) == "" {
		return SignalLogicProcessRequest{}, apperr.BadRequest(`"signalName" is required: send the waitSignalName of the run`)
	}
	// The step is optional, but a client that sends it means to be checked
	// against it: an empty value would silently switch the check off.
	if raw, ok := fields[signalWaitNodeIDField]; ok {
		if err := json.Unmarshal(raw, &req.WaitNodeID); err != nil || strings.TrimSpace(req.WaitNodeID) == "" {
			return SignalLogicProcessRequest{}, apperr.BadRequest(`"waitNodeId", when sent, must be the waitNodeId of the run`)
		}
	}
	if raw, ok := fields[signalPayloadField]; ok {
		if err := json.Unmarshal(raw, &req.Payload); err != nil {
			return SignalLogicProcessRequest{}, apperr.BadRequest(`"payload" must be a JSON object`)
		}
	}
	return req, nil
}

// CancelLogicProcess handles POST /tenants/{tenantId}/logic-processes/{runId}/cancel.
// A finished run answers 409; cancelling an already cancelled run is a no-op.
func (h *LogicHTTP) CancelLogicProcess(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	run, err := h.deps.Svc.CancelLogicProcess(r.Context(), chi.URLParam(r, "runId"))
	if err != nil {
		h.fail(w, r, err, resourceProcessRun)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, run)
}
