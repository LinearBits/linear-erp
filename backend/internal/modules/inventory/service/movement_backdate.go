package service

import (
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// parseMovementTime reads a stock count time (RFC 3339, or a date read as
// that day in the company's time zone loc), fallback when empty.
func parseMovementTime(raw string, fallback time.Time, loc *time.Location) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback, nil
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return t, nil
	}
	if loc == nil {
		loc = time.UTC
	}
	if t, err := time.ParseInLocation(time.DateOnly, trimmed, loc); err == nil {
		return t, nil
	}
	return time.Time{}, apperr.Validation("invalid moved_at timestamp")
}
