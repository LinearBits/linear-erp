package openapicontract

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Record classifies res for op and files it under module.
//
// Soft response-schema check: when Classify returns PASS (documented status)
// and the body is JSON, optionally validate against the OpenAPI response
// content schema via ValidateResponseBody. Schema mismatches are recorded as
// SOFT with detail "response schema mismatch: ..." — intentionally not HARD
// yet, so CI stays green while response-shape drift is surfaced; tighten
// later via GateWithRequiredModulesAndSoftCeilingFor.
func (r *Report) Record(module string, op Operation, res Result) {
	outcome, detail := Classify(op, res)
	entityCreateRejected := isEntityCollectionCreate(op) && res.StatusCode >= http.StatusBadRequest
	if outcome != OutcomePass || entityCreateRejected {
		if problem := responseProblemDetail(res.Body); problem != "" && !strings.Contains(detail, problem) {
			if detail == "" {
				detail = problem
			} else {
				detail = strings.TrimSuffix(detail, ":") + ": " + problem
			}
		}
	}
	// Soft schema validation on documented 2xx PASS paths only. Error responses
	// (4xx/5xx) use the platform error envelope whose shape often diverges from
	// the generic Envelope schema in swagger; demoting those documented statuses
	// to SOFT produced ~19k false positives after jwt/rotate invalidated the
	// sweep token and the remainder correctly returned documented 401s.
	if outcome == OutcomePass && r.spec != nil && res.StatusCode >= 200 && res.StatusCode < 300 {
		if err := ValidateResponseBody(r.spec, op, res.StatusCode, res.Body); err != nil {
			outcome = OutcomeSoft
			detail = "response schema mismatch: " + err.Error()
		}
	}
	entry := OperationResult{
		Operation:      op.Method + " " + op.PathTemplate,
		EntityName:     op.EntityName,
		ReadOnlyEntity: op.ReadOnlyEntity,
		StatusCode:     res.StatusCode,
		Outcome:        outcome,
		Detail:         detail,
	}
	mr := r.moduleResult(module)
	mr.Operations = append(mr.Operations, entry)
	switch outcome {
	case OutcomePass:
		mr.Pass++
	case OutcomeSoft:
		mr.Soft++
	case OutcomeHard:
		mr.Hard++
		mr.Failures = append(mr.Failures, entry)
	}
}

func responseProblemDetail(body []byte) string {
	var payload map[string]any
	if len(body) == 0 || json.Unmarshal(body, &payload) != nil {
		return ""
	}
	return problemDetailFromMap(payload)
}

func problemDetailFromMap(payload map[string]any) string {
	for _, key := range []string{"detail", "message", "error"} {
		value, ok := payload[key]
		if !ok {
			continue
		}
		if nested, ok := value.(map[string]any); ok {
			if detail := problemDetailFromMap(nested); detail != "" {
				return detail
			}
			continue
		}
		text, ok := value.(string)
		if !ok || strings.TrimSpace(text) == "" {
			continue
		}
		text = strings.TrimSpace(text)
		if len(text) > 240 {
			text = text[:240]
		}
		return text
	}
	return ""
}
