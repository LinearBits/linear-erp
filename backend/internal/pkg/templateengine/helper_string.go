package templateengine

import (
	"strings"

	"github.com/aymerick/raymond"
)

func registerStringHelpers() {
	registerHelper("upper", strings.ToUpper)
	registerHelper("lower", strings.ToLower)
	registerHelper("truncate", truncateString)
	registerHelper("default", defaultValue)
	registerHelper("repeat", repeatString)
}

// truncateString cuts s to maxLen characters (not bytes: Arabic text is two
// bytes a letter, and a cut inside one prints a broken character).
func truncateString(s string, maxLen int, _ *raymond.Options) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-3]) + "..."
}

func defaultValue(val any, defaultVal string, _ *raymond.Options) any {
	if isDefaultableValue(val) {
		return defaultVal
	}
	return val
}

func isDefaultableValue(val any) bool {
	switch v := val.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case bool:
		return !v
	default:
		return false
	}
}

// maxRepeatBytes bounds what one {{repeat}} writes. A rule line or a row of
// dots is a few dozen characters; an unbounded count ({{repeat "x" 2000000000}})
// would allocate gigabytes in the API process.
const maxRepeatBytes = 64 << 10

func repeatString(s string, n int) string {
	if n <= 0 || s == "" {
		return ""
	}
	return strings.Repeat(s, min(n, max(maxRepeatBytes/len(s), 1)))
}
