package templateengine

import (
	"fmt"
	"time"

	"github.com/aymerick/raymond"
)

func registerDateHelpers() {
	registerHelper("formatDate", formatDate)
}

func formatDate(dateVal any, format string, _ *raymond.Options) string {
	// A document without the date (no due date) prints nothing, not "<nil>".
	if dateVal == nil {
		return ""
	}
	t, ok := templateTime(dateVal)
	if !ok {
		return fmt.Sprintf("%v", dateVal)
	}

	switch format {
	case "short":
		return t.Format("Jan 2, 2006")
	case "long":
		return t.Format("January 2, 2006")
	case "YYYY-MM-DD":
		return t.Format("2006-01-02")
	case "DD/MM/YYYY":
		return t.Format("02/01/2006")
	case "MM/DD/YYYY":
		return t.Format("01/02/2006")
	case "time":
		return t.Format("15:04")
	case "datetime":
		return t.Format("Jan 2, 2006 15:04")
	default:
		return t.Format(format)
	}
}

func templateTime(dateVal any) (time.Time, bool) {
	switch v := dateVal.(type) {
	case time.Time:
		return v, true
	case string:
		t, err := time.Parse(time.RFC3339, v)
		if err == nil {
			return t, true
		}
		t, err = time.Parse("2006-01-02", v)
		return t, err == nil
	default:
		return time.Time{}, false
	}
}
