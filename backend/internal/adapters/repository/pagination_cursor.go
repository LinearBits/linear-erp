package repository

import (
	"fmt"
	"regexp"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const maxKeysetCursorLen = 128

var keysetCursorPattern = regexp.MustCompile(`^[A-Za-z0-9_\-:.]+$`)

// validateKeysetCursor rejects malformed cursors before they are interpolated into SQL.
func validateKeysetCursor(cursor string) error {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return nil
	}
	if len(cursor) > maxKeysetCursorLen {
		return apperr.BadRequest("cursor exceeds maximum length")
	}
	if !keysetCursorPattern.MatchString(cursor) {
		return apperr.BadRequest("cursor contains invalid characters")
	}
	return nil
}

// cursorHasMore converts an over-fetched page (limit+1 rows) into the client page
// and a has-more flag. remaining is 1 when more rows exist, 0 otherwise.
func cursorHasMore(items []map[string]any, limit int32) ([]map[string]any, int64) {
	if limit <= 0 || int32(len(items)) <= limit {
		return items, 0
	}
	return items[:limit], 1
}

// formatCursorValidationError wraps validation failures for list handlers.
func formatCursorValidationError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("invalid cursor: %w", err)
}
