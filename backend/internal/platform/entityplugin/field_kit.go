package entityplugin

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// DateOnlyLayout is the YYYY-MM-DD layout of a date-only field.
const DateOnlyLayout = "2006-01-02"

// IsBlank reports a missing value: nil or a string of only whitespace.
func IsBlank(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

// Trimmed returns data[field] as a string with surrounding whitespace removed.
func Trimmed(data map[string]any, field string) string {
	return strings.TrimSpace(conv.AsString(data[field]))
}

// ParseDateOnly reads a date-only value: YYYY-MM-DD, the date part of an
// RFC 3339 timestamp, or a time.Time (a stored date column), as midnight UTC.
// A blank value is "field is required"; anything else is "field must be a
// date (YYYY-MM-DD)".
func ParseDateOnly(raw any, field string) (time.Time, error) {
	if t, ok := raw.(time.Time); ok {
		if t.IsZero() {
			return time.Time{}, apperr.Validation(field + " is required")
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	s := strings.TrimSpace(conv.AsString(raw))
	if s == "" {
		return time.Time{}, apperr.Validation(field + " is required")
	}
	if len(s) > len(DateOnlyLayout) && s[len(DateOnlyLayout)] == 'T' {
		if _, err := time.Parse(time.RFC3339Nano, s); err != nil {
			return time.Time{}, apperr.Validation(field + " must be a date (YYYY-MM-DD)")
		}
		s = s[:len(DateOnlyLayout)]
	}
	d, err := time.Parse(DateOnlyLayout, s)
	if err != nil {
		return time.Time{}, apperr.Validation(field + " must be a date (YYYY-MM-DD)")
	}
	return d, nil
}

// WithLockedRow runs fn in one transaction of deps.TxMgr with the stored
// entity row id locked (LockRow), so two lifecycle actions on the same row
// cannot both apply. fn reads and writes through deps.CRUD with txCtx.
func WithLockedRow(
	ctx context.Context,
	deps pluginkit.ServiceDeps,
	entity, id string,
	fn func(txCtx context.Context, row map[string]any) error,
) error {
	return deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := LockRow(txCtx, deps.CRUD, entity, id)
		if err != nil {
			return err
		}
		return fn(txCtx, row)
	})
}
