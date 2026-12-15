package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Machine codes returned as error.code by the public workflow entry points
// (the signed HTTP webhook). Integrators branch on them, so a code is
// never renamed and each failure has one code and one status on every route.
const (
	// CodeWorkflowNotFound (404): no workflow with that id in the tenant, or
	// the tenant segment is not a tenant id at all.
	CodeWorkflowNotFound apperr.Code = "workflow_not_found"
	// CodeTriggerMismatch (404): the workflow exists but does not start from
	// this route (other trigger type).
	CodeTriggerMismatch apperr.Code = "trigger_mismatch"
	// CodeSecretMissing (409): the workflow has no signing secret, so no
	// caller can be authenticated yet.
	CodeSecretMissing apperr.Code = "secret_missing"
	// CodeSignatureMissing (401): the signature header was not sent.
	CodeSignatureMissing apperr.Code = "signature_missing"
	// CodeTimestampInvalid (401): the signed timestamp is absent, malformed or
	// outside the replay window.
	CodeTimestampInvalid apperr.Code = "timestamp_invalid"
	// CodeSignatureInvalid (401): the signature does not match the payload.
	CodeSignatureInvalid apperr.Code = "signature_invalid"
	// CodePayloadTooLarge (413): the request body exceeds the route's limit.
	CodePayloadTooLarge apperr.Code = "payload_too_large"
	// CodeWorkflowDisabled (503): the workflow or its trigger is switched off.
	CodeWorkflowDisabled apperr.Code = "workflow_disabled"
)

// ErrTriggerSecretMissing is returned by Service.WebhookSecret when the
// workflow has no signing secret yet.
var ErrTriggerSecretMissing = errors.New("workflow trigger secret is not configured")

// errNoExecutionRecord reports a service that accepted a trigger without
// returning its execution. It is answered as an internal error.
var errNoExecutionRecord = errors.New("trigger run returned no execution record")

func triggerError(code apperr.Code, status, errorCode int, msg string) *apperr.AppError {
	return &apperr.AppError{Code: code, ErrorCode: errorCode, Message: msg, Status: status}
}

func errWorkflowNotFound() *apperr.AppError {
	return triggerError(CodeWorkflowNotFound, http.StatusNotFound, apperr.ErrCodeNotFound, "workflow not found")
}

func errTriggerMismatch(msg string) *apperr.AppError {
	return triggerError(CodeTriggerMismatch, http.StatusNotFound, apperr.ErrCodeNotFound, msg)
}

func errSecretMissing(msg string) *apperr.AppError {
	return triggerError(CodeSecretMissing, http.StatusConflict, apperr.ErrCodeConflict, msg)
}

// errSigningSecretMissing is errSecretMissing for a workflow whose HTTP
// webhook has no signing secret yet.
func errSigningSecretMissing() *apperr.AppError {
	return errSecretMissing("workflow has no signing secret; issue one before calling this URL")
}

func errSignatureMissing(header string) *apperr.AppError {
	return triggerError(CodeSignatureMissing, http.StatusUnauthorized, apperr.ErrCodeTokenMissing,
		"missing signature: send "+header)
}

func errTimestampInvalid(source string) *apperr.AppError {
	return triggerError(CodeTimestampInvalid, http.StatusUnauthorized, apperr.ErrCodeTokenExpired,
		fmt.Sprintf("%s must be unix seconds within %d minutes of the current time",
			source, int(webhookTimestampTolerance.Minutes())))
}

func errSignatureInvalid() *apperr.AppError {
	return triggerError(CodeSignatureInvalid, http.StatusUnauthorized, apperr.ErrCodeTokenInvalid, "invalid signature")
}

func errPayloadTooLarge(limit int64) *apperr.AppError {
	return triggerError(CodePayloadTooLarge, http.StatusRequestEntityTooLarge, apperr.ErrCodeOutOfRange,
		fmt.Sprintf("request body exceeds %d bytes", limit))
}

func errWorkflowDisabled(msg string) *apperr.AppError {
	return triggerError(CodeWorkflowDisabled, http.StatusServiceUnavailable, apperr.ErrCodeServiceUnavailable, msg)
}

// publicTrigger is one request to a public workflow entry point after tenant
// and company scoping.
type publicTrigger struct {
	r          *http.Request
	operation  string
	workflowID string
	body       []byte
}

func (t *publicTrigger) ctx() context.Context { return t.r.Context() }

// scopePublicTrigger scopes a public request to the tenant in the path and the
// company that owns the workflow, and drops any caller identity: the run acts
// as the workflow owner. It writes the error response itself and reports false
// when the request cannot proceed.
func (h *HTTP) scopePublicTrigger(w http.ResponseWriter, r *http.Request, operation string) (*publicTrigger, bool) {
	logging.SetRequestLogTarget(r.Context(), "workflow", operation)
	t := &publicTrigger{operation: operation, workflowID: chi.URLParam(r, "id")}

	r, err := h.deps.ScopeTriggerRequest(r)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return nil, false
	}
	r, err = ScopeTriggerRequestCompany(r, h.deps.Svc, t.workflowID)
	if err != nil {
		h.respondTriggerError(w, r, err)
		return nil, false
	}
	t.r = r
	return t, true
}

// openPublicTrigger is scopePublicTrigger for a request with a payload: it
// also reads the body, refusing more than maxBody bytes instead of truncating
// (a truncated body would only surface later as a signature mismatch).
func (h *HTTP) openPublicTrigger(w http.ResponseWriter, r *http.Request, operation string, maxBody int64) (*publicTrigger, bool) {
	t, ok := h.scopePublicTrigger(w, r, operation)
	if !ok {
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, t.r.Body, maxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			err = errPayloadTooLarge(maxBody)
		} else {
			err = apperr.BadRequest("request body could not be read")
		}
		platformhttp.RespondError(w, t.r, err)
		return nil, false
	}
	t.body = body
	return t, true
}

// loadTriggerWorkflow returns the workflow when matches accepts its trigger
// and it is enabled. A workflow that does not start from the calling route is
// refused whatever secret the caller holds: scheduled, manual and ERP-event
// workflows are never startable from outside.
func (h *HTTP) loadTriggerWorkflow(t *publicTrigger, matches func(*wftypes.Workflow) bool, mismatch string) (*wftypes.Workflow, error) {
	wf, err := h.deps.Svc.GetWorkflow(t.ctx(), t.workflowID)
	if err != nil {
		return nil, err
	}
	if wf == nil {
		return nil, errWorkflowNotFound()
	}
	if !matches(wf) {
		return nil, errTriggerMismatch(mismatch)
	}
	if !wf.Enabled {
		return nil, errWorkflowDisabled("workflow is disabled")
	}
	return wf, nil
}

// runTrigger runs the workflow to completion and returns its execution record.
func (h *HTTP) runTrigger(t *publicTrigger, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	exec, err := h.deps.Svc.ExecuteTrigger(t.ctx(), t.workflowID, env)
	if err == nil && exec == nil {
		err = errNoExecutionRecord
	}
	return exec, err
}

// respondTriggerError answers a public trigger failure with one shape on every
// route. A missing record is workflow_not_found; other client errors,
// and "temporarily unavailable" keep their own code and message; a cancelled or timed-out request keeps the platform
// mapping; anything else is an internal error whose cause is reported but
// never sent, so no storage or driver text reaches an unauthenticated caller.
func (h *HTTP) respondTriggerError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		platformhttp.RespondError(w, r, err)
		return
	}
	err = h.deps.MapError(err)
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		switch {
		case appErr.Code == apperr.CodeNotFound:
			platformhttp.RespondError(w, r, errWorkflowNotFound())
			return
		case appErr.Status < http.StatusInternalServerError,
			appErr.Status == http.StatusServiceUnavailable:
			platformhttp.RespondError(w, r, appErr)
			return
		}
	}
	platformhttp.RespondError(w, r, apperr.Internal("workflow trigger failed", err))
}
