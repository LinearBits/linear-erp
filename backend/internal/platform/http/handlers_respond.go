package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"

	sharedhttputil "github.com/LinearBits/linear-bits/shared/httputil"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		if isClientGoneWriteError(err) {
			return
		}
		ctx := logging.RootContext("http", "write_json")
		logging.InfraEvent(
			ctx, slog.LevelWarn, "http.write_json.encode_failed",
			slog.Int("status", status),
			logging.ErrorAttr(err),
		)
	}
}

func isClientGoneWriteError(err error) bool {
	return logging.IsContextCanceled(err) || sharedhttputil.IsClientGoneWriteError(err)
}

// SUCCESS RESPONSE TYPES
// Response is the standard top-level envelope for successful API responses.
type Response struct {
	Data any            `json:"data,omitempty"`
	Meta map[string]any `json:"meta,omitempty"`
}

// RespondJSON writes a status code and standard JSON response. Use for all success paths.
func RespondJSON(w http.ResponseWriter, status int, data any) {
	WriteJSON(w, status, Response{Data: data})
}

// RespondNoContent writes a 204 No Content response with no body, as required by RFC 9110.
func RespondNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// RespondJSONWithMeta writes a status code, data, and metadata (like pagination).
func RespondJSONWithMeta(w http.ResponseWriter, status int, data any, meta map[string]any) {
	WriteJSON(w, status, Response{Data: data, Meta: meta})
}

// Problem aliases the unified top-level RFC 7807 error envelope shared across
// Core Platform, Learn, ERP, and Jobs.
type Problem = sharedhttputil.Problem

type problemEnvelope struct {
	problem sharedhttputil.Problem
	err     error
	appErr  *apperr.AppError
	busy    bool
}

// internalErrorDetail gates whether a 500 internal_error response carries the
// error's own message and details. Those can embed wrapped driver/SQL text
// (apperr.Wrap appends err.Error()), so they are hidden unless the composition
// root opts in for development/test via ConfigureInternalErrorDetail. Clients
// still get the request_id to quote when reporting the failure.
var internalErrorDetail atomic.Bool

// internalErrorClientMessage replaces the message of a hidden 500 response.
const internalErrorClientMessage = "An internal error occurred. Quote the request ID when reporting it."

// ConfigureInternalErrorDetail sets whether 500 responses expose error detail.
func ConfigureInternalErrorDetail(expose bool) {
	internalErrorDetail.Store(expose)
}

func buildProblemEnvelope(r *http.Request, err error) problemEnvelope {
	err, busy := whenBusy(err)
	status := apperr.HTTPStatus(err)
	code := string(apperr.ToCode(err))
	detail := apperr.ClientMessage(err)
	// Hide internal detail on 500 and unexpected 5xx statuses (502/504/etc.)
	// while preserving intentional 503 Service Unavailable operational messages
	// (e.g. "redis required for idempotency" or rule refusals).
	hideDetail := status >= http.StatusInternalServerError &&
		status != http.StatusServiceUnavailable &&
		!internalErrorDetail.Load()
	if hideDetail {
		detail = internalErrorClientMessage
	}
	var reason string
	if !hideDetail {
		reason = apperr.CanonicalReason(err)
	}
	problem := sharedhttputil.NewProblem(r, status, code, detail)
	problem.Type = rfc7807ErrorType(code)
	problem.Reason = reason
	problem.ErrorCode = apperr.ToErrorCode(err)
	envelope := problemEnvelope{
		problem: problem,
		err:     err,
		busy:    busy,
	}
	if errors.As(err, &envelope.appErr) && envelope.appErr.Details != nil && !hideDetail {
		envelope.problem.Details = envelope.appErr.Details
	}
	return envelope
}

func writeProblemEnvelope(w http.ResponseWriter, r *http.Request, envelope problemEnvelope, reportInternal bool) {
	if reportInternal && envelope.problem.Status >= http.StatusInternalServerError {
		reportInternalError(r, envelope.problem.Status, envelope.problem.Code, envelope.err)
	}
	if envelope.busy {
		w.Header().Set("Retry-After", "1")
	}
	sharedhttputil.WriteProblem(w, r, envelope.problem)
}

// RespondError writes a consistent error response using platform/errors. If err is an
// [apperr.AppError], status and body (code, message, error_code, details, request_id) come from it;
// otherwise status is 500 and message is a safe generic string. Use for all handler error paths.
func RespondError(w http.ResponseWriter, r *http.Request, err error) {
	writeProblemEnvelope(w, r, buildProblemEnvelope(r, err), true)
}

// ContinueOrRespond writes err and returns false when err is set. Handlers use it
// so a failed tenant or permission check stops the request before any work runs.
func ContinueOrRespond(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return true
	}
	RespondError(w, r, err)
	return false
}

func respondErrorWithoutReporting(w http.ResponseWriter, r *http.Request, err error) {
	writeProblemEnvelope(w, r, buildProblemEnvelope(r, err), false)
}

const defaultErrorTypeBaseURL = "https://errors.example.com/"

var errorTypeBaseURL atomic.Value // string

// ConfigureErrorTypeBaseURL sets the prefix of RFC 7807 problem `type` URIs.
// When base is empty, ERP leaves shared/httputil's host-configured base URL
// untouched so embedded ERP never overwrites Core/Learn/Jobs problem URIs.
func ConfigureErrorTypeBaseURL(base string) {
	base = strings.TrimSpace(base)
	if base == "" {
		return
	}
	normalized := strings.TrimRight(base, "/") + "/"
	errorTypeBaseURL.Store(normalized)
	sharedhttputil.ConfigureErrorTypeBaseURL(normalized)
}

func resetErrorTypeBaseURL() {
	errorTypeBaseURL.Store("")
	sharedhttputil.ConfigureErrorTypeBaseURL("")
}

func rfc7807ErrorType(code string) string {
	base, _ := errorTypeBaseURL.Load().(string)
	if base == "" {
		base = defaultErrorTypeBaseURL
	}
	if code == "" {
		return base + "unknown"
	}
	return base + code
}

func reportInternalError(r *http.Request, status int, errorCode string, err error) {
	if r == nil {
		return
	}
	observability.UpdateSentryHTTPTransaction(
		r.Context(),
		observability.SentryTransactionFromContext(r.Context()),
		r.Method,
		matchedRoutePattern(r),
	)
	observability.ReportError(r.Context(), err, map[string]string{
		"event":      "http.response.error",
		"method":     r.Method,
		"route":      matchedRoutePattern(r),
		"status":     http.StatusText(status),
		"error_code": errorCode,
	})
}

func buildProbePayload(status string, checks map[string]string, extras map[string]any) map[string]any {
	payload := map[string]any{
		"status": status,
		"checks": checks,
	}
	for k, v := range extras {
		payload[k] = v
	}
	return payload
}

func writeProbePayload(w http.ResponseWriter, httpStatus int, status string, checks map[string]string, extras map[string]any) {
	WriteJSON(w, httpStatus, buildProbePayload(status, checks, extras))
}

// DecodeJSONObject reads a bounded JSON object body into dst. On invalid JSON
// returns an [apperr.BadRequest] (or [apperr.PayloadTooLarge] above
// MaxRequestBodyBytes) suitable for [RespondError]. Empty or null bodies become
// an empty map.
func DecodeJSONObject(r *http.Request, dst *map[string]any) error {
	var raw map[string]any
	err := sharedhttputil.DecodeJSONInto(nil, r, &raw, MaxRequestBodyBytes, false)
	switch {
	case err == nil:
	case errors.Is(err, sharedhttputil.ErrEmptyBody), errors.Is(err, sharedhttputil.ErrNullBody):
		raw = map[string]any{}
	case errors.Is(err, sharedhttputil.ErrRequestTooLarge):
		return apperr.PayloadTooLarge("request body too large")
	default:
		return apperr.BadRequest("invalid JSON payload")
	}
	if raw == nil {
		raw = map[string]any{}
	}
	*dst = raw
	return nil
}
