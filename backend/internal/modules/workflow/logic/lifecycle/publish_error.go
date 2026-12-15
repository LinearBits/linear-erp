package lifecycle

import (
	"fmt"
	"strings"
)

// PublishValidationError is returned when publish checks fail. It carries the
// full report and no HTTP mapping of its own: the module's error exit turns it
// into the one response shape that publish and submit share (HTTP 422,
// details {validation, failedChecks}).
type PublishValidationError struct {
	Report ValidationReport
}

func (e *PublishValidationError) Error() string {
	if e == nil {
		return "publish validation failed"
	}
	var failed []string
	for _, c := range e.Report.Checks {
		if c.Status == StatusFail {
			label := c.Label
			if c.Detail != "" {
				label = fmt.Sprintf("%s: %s", c.Label, c.Detail)
			}
			failed = append(failed, label)
		}
	}
	if len(failed) == 0 {
		return "publish validation failed"
	}
	return "publish validation failed: " + strings.Join(failed, "; ")
}
