// Package reportsettings validates the company's Reports settings (Settings >
// Reports): system_settings rows of the "reports" category. The tenant app
// reads them (the reports dashboard, the financial statements, the audit log
// and report exports); a value outside its options is refused on save, so a
// report never opens on garbage.
package reportsettings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Category is the system_settings category of these settings.
const Category = "reports"

// Setting keys.
const (
	KeyDefaultPeriod   = "default_date_range"
	KeyAutoRefresh     = "auto_refresh"
	KeyRefreshMinutes  = "refresh_interval_minutes"
	KeyExportFormat    = "default_export_format"
	ReportDefaultValue = "report_default"
)

// Periods a report can open on; ReportDefaultValue keeps each report's own.
var Periods = []string{
	ReportDefaultValue, "today", "this_week", "this_month", "this_quarter", "this_year",
	"last_month", "last_quarter", "last_year",
}

// ExportFormats a report export can default to.
var ExportFormats = []string{"csv", "xlsx"}

// Validate checks one setting's decoded value. A key this package does not
// know is refused: a report setting nothing reads is a bug.
func Validate(key string, value any) error {
	switch key {
	case KeyDefaultPeriod:
		if s, _ := value.(string); !slices.Contains(Periods, s) {
			return apperr.Validation("reports open on one of: " + strings.Join(Periods, ", "))
		}
	case KeyAutoRefresh:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("auto-refresh is on or off")
		}
	case KeyRefreshMinutes:
		n, ok := wholeNumber(value)
		if !ok || n < 1 || n > 60 {
			return apperr.Validation("refresh every 1 to 60 minutes")
		}
	case KeyExportFormat:
		if s, _ := value.(string); !slices.Contains(ExportFormats, s) {
			return apperr.Validation("export files as csv or xlsx")
		}
	default:
		return apperr.Validation(fmt.Sprintf("unknown reports setting %q", key))
	}
	return nil
}

// ValidateRow validates a system_settings write: rows of other categories
// pass untouched.
func ValidateRow(category, key string, raw any) error {
	if strings.TrimSpace(category) != Category {
		return nil
	}
	return Validate(strings.TrimSpace(key), workflowsettings.DecodeValue(raw))
}

func wholeNumber(value any) (int, bool) {
	switch v := value.(type) {
	case float64:
		return int(v), v == float64(int(v))
	case int:
		return v, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		return n, err == nil
	}
	return 0, false
}
