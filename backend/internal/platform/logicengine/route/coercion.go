package route

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// trimString normalizes a string value, stripping a single layer of wrapping
// double-quotes (decision tables sometimes emit JSON-quoted string literals).
func trimString(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// coerceRole tolerantly converts a decision-table / JSON output value into a
// role string. It accepts plain strings, json.Number, fmt.Stringer, and
// integer/float numerics (whole floats are formatted without a trailing ".0").
// A present-but-uncoercible value is logged rather than silently dropped.
func coerceRole(ctx context.Context, field string, v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(trimString(x))
	case json.Number:
		return strings.TrimSpace(trimString(x.String()))
	case fmt.Stringer:
		return strings.TrimSpace(trimString(x.String()))
	case bool:
		logUncoercible(ctx, field, v)
		return ""
	case float32:
		return formatFloat(float64(x))
	case float64:
		return formatFloat(x)
	case int:
		return strconv.FormatInt(int64(x), 10)
	case int8:
		return strconv.FormatInt(int64(x), 10)
	case int16:
		return strconv.FormatInt(int64(x), 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint:
		return strconv.FormatUint(uint64(x), 10)
	case uint8:
		return strconv.FormatUint(uint64(x), 10)
	case uint16:
		return strconv.FormatUint(uint64(x), 10)
	case uint32:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	default:
		logUncoercible(ctx, field, v)
		return ""
	}
}

// formatFloat renders a numeric role id as a string, dropping a trailing ".0"
// for whole values so 7.0 -> "7".
func formatFloat(f float64) string {
	if f == math.Trunc(f) && !math.IsInf(f, 0) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// coerceBool tolerantly converts a decision-table output value into a bool.
// Accepts native bool, the strings true/false/1/0 (case-insensitive), and
// numeric non-zero. A present-but-uncoercible value is logged and treated as
// false.
func coerceBool(ctx context.Context, field string, v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		switch strings.ToLower(strings.TrimSpace(trimString(x))) {
		case "true", "1":
			return true
		case "false", "0", "":
			return false
		default:
			logUncoercible(ctx, field, v)
			return false
		}
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f != 0
		}
		logUncoercible(ctx, field, v)
		return false
	case float32:
		return x != 0
	case float64:
		return x != 0
	case int:
		return x != 0
	case int8:
		return x != 0
	case int16:
		return x != 0
	case int32:
		return x != 0
	case int64:
		return x != 0
	case uint:
		return x != 0
	case uint8:
		return x != 0
	case uint16:
		return x != 0
	case uint32:
		return x != 0
	case uint64:
		return x != 0
	default:
		logUncoercible(ctx, field, v)
		return false
	}
}
