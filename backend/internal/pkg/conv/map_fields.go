package conv

import "strings"

// FirstString returns the first non-empty trimmed string value m holds under
// keys, in order, or "".
func FirstString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := m[key].(string); ok {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}
