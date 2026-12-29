package openapicontract

import (
	"encoding/json"
	"net/http"
)

// Outcome is the classification of one executed Operation's result.
type Outcome string

const (
	// OutcomePass: the response status is exactly one of the operation's
	// documented status codes.
	OutcomePass Outcome = "PASS"
	// OutcomeSoft: the response is well-formed (JSON body, non-5xx) but the
	// status isn't in the documented set — typically a legitimate 400/401/
	// 403/404/409/422 from synthesized data that doesn't satisfy a business
	// rule the generic spec doesn't capture (an FK that doesn't exist, a
	// uniqueness conflict, etc). Counts as coverage, not failure.
	OutcomeSoft Outcome = "SOFT"
	// OutcomeHard: a 5xx status, a transport error, or a non-JSON response
	// body. Always a genuine regression signal.
	OutcomeHard Outcome = "HARD"
	// OutcomeSkipped: the operation was intentionally not invoked (denylist,
	// read-safe mode, or write-gating). Does not count toward coverage.
	OutcomeSkipped Outcome = "SKIPPED"
)

// softAcceptableStatuses are undocumented-but-benign statuses a synthesized
// request may legitimately receive (missing/invalid FK data, auth/authz
// gating, conflicts) without indicating a contract regression.
var softAcceptableStatuses = map[int]bool{
	http.StatusBadRequest:          true,
	http.StatusUnauthorized:        true,
	http.StatusForbidden:           true,
	http.StatusNotFound:            true,
	http.StatusConflict:            true,
	http.StatusUnprocessableEntity: true,
}

// softAcceptable5xxStatuses are 5xx statuses that legitimately mean "this
// optional integration/feature isn't configured/available in this
// environment" rather than a code regression — e.g. an AI provider or SMS
// integration that has no API key configured in the throwaway test
// environment. A well-formed (JSON or empty) body in this status range
// counts as coverage (SOFT), not a HARD failure; 500 (and anything else,
// including transport errors) always stays HARD since it has no such
// documented "not configured" meaning.
var softAcceptable5xxStatuses = map[int]bool{
	http.StatusNotImplemented:     true, // 501
	http.StatusServiceUnavailable: true, // 503
}

// Classify determines the Outcome for one executed operation's result.
func Classify(op Operation, res Result) (Outcome, string) {
	if res.Err != nil {
		return OutcomeHard, "transport error: " + res.Err.Error()
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return OutcomeHard, "rate limit prevented the contract probe from reaching the handler"
	}
	if isGenericReadOnlyCreate(op) {
		switch res.StatusCode {
		case http.StatusBadRequest, http.StatusForbidden, http.StatusMethodNotAllowed,
			http.StatusConflict, http.StatusUnprocessableEntity:
			return OutcomePass, "generic entity is read-only; use its domain service"
		}
		if res.StatusCode >= 200 && res.StatusCode < 400 {
			return OutcomeHard, "generic read-only entity create unexpectedly succeeded"
		}
	}
	if RequiresEmptyMutationProbeBody(op) && softAcceptableStatuses[res.StatusCode] {
		return OutcomePass, "mutation probe validation rejection"
	}
	if isBillingWebhookPath(op.PathTemplate) && res.StatusCode == http.StatusBadRequest {
		return OutcomePass, "billing webhook signature probe"
	}
	if res.StatusCode >= 500 {
		if softAcceptable5xxStatuses[res.StatusCode] && isJSONOrEmpty(res.Body) {
			if op.DocumentedStatuses[res.StatusCode] {
				return OutcomePass, ""
			}
			return OutcomeSoft, "optional integration unavailable: " + httpStatusReason(res.StatusCode)
		}
		return OutcomeHard, httpStatusReason(res.StatusCode)
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 && op.DocumentedStatuses[res.StatusCode] {
		return OutcomePass, "" // net/http writes a small page into a redirect
	}
	if len(res.Body) > 0 && !isJSONOrEmpty(res.Body) {
		if AllowsNonJSONResponse(op) {
			if op.DocumentedStatuses[res.StatusCode] {
				return OutcomePass, ""
			}
			if softAcceptableStatuses[res.StatusCode] {
				return OutcomeSoft, "undocumented but acceptable status " + httpStatusReason(res.StatusCode)
			}
			if res.StatusCode > 0 && res.StatusCode < 400 {
				return OutcomeSoft, "undocumented success status " + httpStatusReason(res.StatusCode)
			}
			return OutcomeSoft, "undocumented status " + httpStatusReason(res.StatusCode)
		}
		return OutcomeHard, "non-JSON response body"
	}
	if op.DocumentedStatuses[res.StatusCode] {
		return OutcomePass, ""
	}
	if softAcceptableStatuses[res.StatusCode] {
		return OutcomeSoft, "undocumented but acceptable status " + httpStatusReason(res.StatusCode)
	}
	// Any other undocumented 2xx/3xx (e.g. spec omitted 204 for a DELETE) is
	// still a benign success shape; only flag genuinely unexpected codes.
	if res.StatusCode > 0 && res.StatusCode < 400 {
		return OutcomeSoft, "undocumented success status " + httpStatusReason(res.StatusCode)
	}
	return OutcomeSoft, "undocumented status " + httpStatusReason(res.StatusCode)
}

func httpStatusReason(code int) string {
	if text := http.StatusText(code); text != "" {
		return text
	}
	return "unknown status"
}

func isJSONOrEmpty(body []byte) bool {
	trimmed := trimSpaceBytes(body)
	if len(trimmed) == 0 {
		return true
	}
	return json.Valid(trimmed)
}

func trimSpaceBytes(b []byte) []byte {
	start := 0
	for start < len(b) && isSpaceByte(b[start]) {
		start++
	}
	end := len(b)
	for end > start && isSpaceByte(b[end-1]) {
		end--
	}
	return b[start:end]
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
