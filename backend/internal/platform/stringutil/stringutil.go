package stringutil

import "strings"

// FirstNonEmpty returns the first value that is non-empty after trimming whitespace.
// Returns "" if all values are empty.
func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// SplitName splits a full name into first and last name parts.
// It assumes the first word is the first name and everything else is the last name.
func SplitName(v string) (string, string) {
	parts := strings.Fields(strings.TrimSpace(v))
	if len(parts) == 0 {
		return "", ""
	}
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

// Truncate returns s truncated to maxLen runes. Non-positive limits return s.
func Truncate(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	count := 0
	for i := range s {
		if count == maxLen {
			return s[:i]
		}
		count++
	}
	return s
}
