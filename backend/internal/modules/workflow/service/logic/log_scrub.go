package logic

import "github.com/LinearBits/linear-erp/internal/modules/workflow/redact"

// ScrubExecutionTrace redacts credentials (secret-named keys, header pairs,
// secrets in URLs and error text) from workflow execution traces before they
// are persisted to logic_executions.
func ScrubExecutionTrace(trace map[string]any) map[string]any {
	if len(trace) == 0 {
		return trace
	}
	return redact.Map(trace)
}
