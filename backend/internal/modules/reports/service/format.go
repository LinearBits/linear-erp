package service

import (
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var allowedScheduledReportFormats = map[string]bool{
	"html": true, "json": true, "csv": true,
}

// ValidateScheduledReportFormat ensures scheduled report output format is supported.
func ValidateScheduledReportFormat(format string) error {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		return nil
	}
	if allowedScheduledReportFormats[f] {
		return nil
	}
	return apperr.BadRequest("unsupported scheduled report format: " + format)
}
