// Package csvcell makes values safe to open as cells of a spreadsheet.
package csvcell

import (
	"math"
	"strconv"
	"strings"
)

// BOM marks a CSV file as UTF-8 for spreadsheet applications.
const BOM = "\uFEFF"

// Safe neutralises spreadsheet formula injection: a cell starting with
// = + - @ (or a tab/CR that Excel strips before one) is prefixed with an
// apostrophe so it opens as text. Plain numbers such as -12.5 are left as-is.
func Safe(v string) string {
	trimmed := strings.TrimLeft(v, " \t\r\n")
	if trimmed == "" {
		return v
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		if n, err := strconv.ParseFloat(trimmed, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return v
		}
		return "'" + v
	}
	return v
}
