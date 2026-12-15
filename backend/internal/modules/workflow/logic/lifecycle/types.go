package lifecycle

import decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"

// Check status values for publish readiness reports.
const (
	StatusPass = "pass"
	StatusFail = "fail"
	StatusSkip = "skip"
	StatusWarn = "warn"
)

// ValidationCheck is one publish readiness item. Issues carries the findings
// behind a decision-table lint check, one per table row or column.
type ValidationCheck struct {
	ID     string                    `json:"id"`
	Label  string                    `json:"label"`
	Status string                    `json:"status"`
	Detail string                    `json:"detail,omitempty"`
	Issues []decisiontable.LintIssue `json:"issues,omitempty"`
}

// ValidationReport is returned by the validate endpoint before publish.
type ValidationReport struct {
	Valid  bool              `json:"valid"`
	Checks []ValidationCheck `json:"checks"`
}
