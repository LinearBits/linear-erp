package http

import (
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// expectedUpdatedAtField is the reserved body field of an update that carries the
// updated_at of the copy the caller edited. It is a precondition, never a column.
const expectedUpdatedAtField = "__if_updated_at"

// takeExpectedUpdatedAt removes the precondition from the patch and returns it.
// A value that is not a timestamp is refused: passing it would save without the
// check the caller asked for. null and "" mean the caller holds no version.
func takeExpectedUpdatedAt(data map[string]any) (string, bool, error) {
	raw, present := data[expectedUpdatedAtField]
	if !present {
		return "", false, nil
	}
	delete(data, expectedUpdatedAtField)
	if raw == nil {
		return "", false, nil
	}
	text, isText := raw.(string)
	text = strings.TrimSpace(text)
	if isText && text == "" {
		return "", false, nil
	}
	if _, ok := parseVersionInstant(text); !isText || !ok {
		return "", false, apperr.BadRequest(expectedUpdatedAtField + " must be the record's updated_at timestamp")
	}
	return text, true, nil
}

// updatedAtUnchanged reports whether the stored row is still the version the caller
// edited. A row without a readable updated_at, or an unreadable expectation, cannot
// be compared and passes: the precondition guards records that carry a version.
func updatedAtUnchanged(stored any, expected string) bool {
	want, ok := parseVersionInstant(expected)
	if !ok {
		return true
	}
	have, ok := parseVersionInstant(stored)
	if !ok {
		return true
	}
	// Rows travel as JSON with microsecond stamps; compare at that precision.
	return have.Truncate(time.Microsecond).Equal(want.Truncate(time.Microsecond))
}

func parseVersionInstant(value any) (time.Time, bool) {
	switch v := value.(type) {
	case time.Time:
		return v, !v.IsZero()
	case *time.Time:
		if v == nil || v.IsZero() {
			return time.Time{}, false
		}
		return *v, true
	case string:
		text := strings.TrimSpace(v)
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999"} {
			if parsed, err := time.Parse(layout, text); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}
