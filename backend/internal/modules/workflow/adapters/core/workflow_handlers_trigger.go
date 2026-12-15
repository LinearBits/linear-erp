package core

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const maxHTTPTriggerBody = 10 << 20

// TriggerHTTP handles POST /trigger/{tenantId}/workflows/{id} (PUBLIC). The
// caller signs the request with the workflow's own signing secret, and only a
// workflow whose trigger is an HTTP webhook runs. ?async=1 (or
// X-Workflow-Async: true) answers 202 at once; otherwise the reply is the run
// id and status once the run has finished. With an Idempotency-Key header a
// repeated call starts nothing: it is answered from the run the first call
// started.
func (h *HTTP) TriggerHTTP(w http.ResponseWriter, r *http.Request) {
	t, ok := h.openPublicTrigger(w, r, "trigger_http", maxHTTPTriggerBody)
	if !ok {
		return
	}
	if !h.verifyWebhookTrigger(w, t) {
		return
	}
	if _, err := h.loadTriggerWorkflow(t, httpTrigger, "workflow has no HTTP trigger"); err != nil {
		h.respondTriggerError(w, t.r, err)
		return
	}
	idempotencyKey, err := webhookIdempotencyKey(t.r.Header, t.workflowID)
	if err != nil {
		h.respondTriggerError(w, t.r, err)
		return
	}

	env := withIdempotencyKey(h.deps.Svc.EnvForContext(t.ctx()), idempotencyKey)
	env.HTTPTrigger = httpTriggerData(t.r, t.body)

	if t.r.URL.Query().Get("async") == "1" || strings.EqualFold(t.r.Header.Get("X-Workflow-Async"), "true") {
		exec, err := h.deps.Svc.ExecuteTriggerAsync(t.ctx(), t.workflowID, env)
		if err == nil && exec == nil {
			err = errNoExecutionRecord
		}
		if err != nil {
			h.respondTriggerError(w, t.r, err)
			return
		}
		platformhttp.RespondJSON(w, http.StatusAccepted, map[string]any{
			"executionId": exec.ID,
			"status":      exec.Status,
		})
		return
	}

	exec, err := h.runTrigger(t, env)
	if err != nil {
		h.respondTriggerError(w, t.r, err)
		return
	}
	// The full execution record holds every node's inputs and outputs.
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"executionId": exec.ID,
		"workflowId":  exec.WorkflowID,
		"status":      exec.Status,
	})
}

// verifyWebhookTrigger authenticates an HTTP webhook call with the workflow's
// own signing secret, then checks that the workflow module is on for the
// tenant. It writes the error response itself.
func (h *HTTP) verifyWebhookTrigger(w http.ResponseWriter, t *publicTrigger) bool {
	secret, err := h.deps.Svc.WebhookSecret(t.ctx(), t.workflowID)
	if errors.Is(err, ErrTriggerSecretMissing) {
		err = errSigningSecretMissing()
	}
	if err == nil {
		err = verifyWebhookSignature(t.r.Header, t.body, secret, time.Now())
	}
	if err == nil {
		err = h.deps.CheckPluginEnabled(t.ctx())
	}
	if err != nil {
		h.respondTriggerError(w, t.r, err)
		return false
	}
	return true
}

func httpTriggerData(r *http.Request, body []byte) *wfhttp.HTTPTriggerData {
	return &wfhttp.HTTPTriggerData{
		Method:      r.Method,
		URL:         r.URL.String(),
		Path:        r.URL.Path,
		Headers:     triggerRequestHeaders(r.Header),
		QueryParams: flatQuery(r.URL.Query()),
		Body:        string(body),
		ContentType: r.Header.Get("Content-Type"),
	}
}

func flatQuery(q url.Values) map[string]string {
	out := make(map[string]string, len(q))
	for k, vs := range q {
		out[k] = strings.Join(vs, ",")
	}
	return out
}

// sensitiveTriggerHeaders are request headers never handed to a workflow run
// (they would be persisted in its trace): caller credentials and the webhook
// signatures/secrets that authenticated the request.
var sensitiveTriggerHeaders = map[string]bool{
	"authorization":       true,
	"proxy-authorization": true,
	"cookie":              true,
	"x-api-key":           true,
	"x-csrf-token":        true,
	"x-hub-signature":     true,
	"x-hub-signature-256": true,
}

func triggerRequestHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vs := range h {
		k = strings.ToLower(k)
		if sensitiveTriggerHeaders[k] {
			continue
		}
		out[k] = strings.Join(vs, ",")
	}
	return out
}

// TriggerWorkflowTest handles POST /{tenantId}/workflows/{id}/trigger-test.
// Authenticated test webhook: captures payload, runs the workflow tagged mode=test,
// and does not require the workflow to be enabled.
func (h *HTTP) TriggerWorkflowTest(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "trigger_test")
	if !h.allowWorkflow(w, r, plugincaps.ActionManage) {
		return
	}
	workflowID := chi.URLParam(r, "id")
	// A body over the limit is refused, never cut short: the test would run
	// with half a payload and pass or fail for the wrong reason.
	const maxBody = 1 << 20
	defer r.Body.Close()
	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			platformhttp.RespondError(w, r, errPayloadTooLarge(maxBody))
			return
		}
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	var params map[string]any
	if len(rawBody) > 0 {
		if err := json.Unmarshal(rawBody, &params); err != nil {
			params = map[string]any{"body": string(rawBody)}
		}
	}
	if params == nil {
		params = map[string]any{}
	}
	td := httpTriggerData(r, rawBody)
	env := h.deps.Svc.EnvForContext(r.Context())
	env.HTTPTrigger = td
	env.Parameters = params
	env.TestRun = true
	exec, err := h.deps.Svc.ExecuteTrigger(r.Context(), workflowID, env)
	if err == nil && exec == nil {
		err = errNoExecutionRecord
	}
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, wftypes.TriggerTestResponse{
		ExecutionID: exec.ID,
		Status:      exec.Status,
		Mode:        exec.Mode,
		Captured: map[string]any{
			"method":  r.Method,
			"headers": td.Headers,
			"query":   td.QueryParams,
			"body":    string(rawBody),
		},
	})
}

// httpTrigger reports whether a workflow starts from an HTTP webhook.
func httpTrigger(wf *wftypes.Workflow) bool {
	return wf.Trigger == wftypes.TriggerHTTPHook
}
