package postgres

import (
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// TextOptional returns a valid pgtype.Text for non-empty trimmed strings.
func TextOptional(value string) pgtype.Text {
	var t pgtype.Text
	value = strings.TrimSpace(value)
	if value == "" {
		return t
	}
	if err := t.Scan(value); err != nil {
		return pgtype.Text{String: value, Valid: true}
	}
	return t
}

// UUIDOptional returns a valid pgtype.UUID for non-empty strings.
func UUIDOptional(value string) pgtype.UUID {
	value = strings.TrimSpace(value)
	if value == "" {
		return pgtype.UUID{Valid: false}
	}
	var id pgtype.UUID
	_ = id.Scan(value)
	return id
}

// NumericFromFloat64 converts f to pgtype.Numeric (6 decimal places).
func NumericFromFloat64(f float64) pgtype.Numeric {
	return NumericFromAmount(f, 6)
}

// NumericFromAmount encodes f as pgtype.Numeric from a fixed-decimal string
// so ledger amounts are not stored from a binary float bit pattern.
func NumericFromAmount(f float64, decimals int) pgtype.Numeric {
	if decimals < 0 {
		decimals = 0
	}
	var n pgtype.Numeric
	_ = n.Scan(strconv.FormatFloat(f, 'f', decimals, 64))
	return n
}

// NumericOne returns pgtype.Numeric for 1.
func NumericOne() pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan("1")
	return n
}

// TimestamptzFromTime returns a valid pgtype.Timestamptz for non-zero times (UTC).
func TimestamptzFromTime(t time.Time) pgtype.Timestamptz {
	var out pgtype.Timestamptz
	if t.IsZero() {
		return out
	}
	_ = out.Scan(t.UTC())
	return out
}

// TimestamptzFromPtr returns a valid pgtype.Timestamptz for non-nil, non-zero times.
func TimestamptzFromPtr(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return TimestamptzFromTime(*t)
}
