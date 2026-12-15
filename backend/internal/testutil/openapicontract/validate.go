package openapicontract

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/getkin/kin-openapi/openapi3"
)

// ValidateResponseBody checks body against the OpenAPI application/json
// response schema for the given status, when one is declared. Returns nil
// when there is nothing to validate (empty/non-JSON body, undocumented
// status, or no JSON content schema). spec may be nil — validation still
// uses op.Spec.Responses; spec is reserved for callers that need component
// resolution beyond what the loaded operation already inlines.
//
// Schema mismatches are treated as SOFT by Report.Record (not HARD) so CI
// can surface drift without mass failures; tighten later via soft ceiling.
func ValidateResponseBody(spec *Spec, op Operation, status int, body []byte) error {
	_ = spec // reserved for future component-ref resolution against Spec.Doc
	trimmed := trimSpaceBytes(body)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return nil
	}
	schema := responseJSONSchema(op, status)
	if schema == nil {
		return nil
	}
	var value any
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return fmt.Errorf("decode response body: %w", err)
	}
	if err := schema.VisitJSON(value); err != nil {
		return err
	}
	return nil
}

func responseJSONSchema(op Operation, status int) *openapi3.Schema {
	if op.Spec == nil || op.Spec.Responses == nil {
		return nil
	}
	ref := op.Spec.Responses.Status(status)
	if ref == nil || ref.Value == nil {
		// Fall back to exact string key when Status() patterned match misses.
		if m := op.Spec.Responses.Map(); m != nil {
			ref = m[strconv.Itoa(status)]
		}
	}
	if ref == nil || ref.Value == nil || ref.Value.Content == nil {
		return nil
	}
	mt := ref.Value.Content.Get("application/json")
	if mt == nil || mt.Schema == nil || mt.Schema.Value == nil {
		return nil
	}
	return mt.Schema.Value
}
