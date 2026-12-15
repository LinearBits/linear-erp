package service

import (
	"fmt"
	"strings"
	"time"
)

// mapDate reads a date column (time or YYYY-MM-DD text) as midnight UTC.
func mapDate(m map[string]any, key string) (time.Time, bool) {
	switch t := m[key].(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, false
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
	case string:
		raw := strings.TrimSpace(t)
		if len(raw) >= 10 {
			if d, err := time.Parse("2006-01-02", raw[:10]); err == nil {
				return d, true
			}
		}
	}
	return time.Time{}, false
}

func mapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

func mapBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(t, "true") || t == "1"
	default:
		return false
	}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// isAttendanceEntry reports whether attendance sync wrote the entry.
func isAttendanceEntry(entry map[string]any) bool {
	return strings.EqualFold(mapString(entry, "source"), entrySourceAttendance)
}
