package conv

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ToFloat64 converts common numeric types from map values to float64. Returns 0 for nil or unsupported types.
// JSON payloads sometimes send quantities as strings (e.g. "10"); those are parsed as decimals.
func ToFloat64(v any) float64 {
	f, _ := AsFloat64(v)
	return f
}

// AsFloat64 converts finite numeric JSON/CRUD values and reports whether conversion succeeded.
func AsFloat64(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return finiteFloat64(val)
	case float32:
		return finiteFloat64(float64(val))
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	case int32:
		return float64(val), true
	case int16:
		return float64(val), true
	case int8:
		return float64(val), true
	case uint:
		return float64(val), true
	case uint64:
		return float64(val), true
	case uint32:
		return float64(val), true
	case uint16:
		return float64(val), true
	case uint8:
		return float64(val), true
	case json.Number:
		f, err := val.Float64()
		if err != nil {
			return 0, false
		}
		return finiteFloat64(f)
	case string:
		s := strings.TrimSpace(val)
		s = strings.Trim(s, `"'`)
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		return finiteFloat64(f)
	default:
		return 0, false
	}
}

func finiteFloat64(value float64) (float64, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

// ToInt converts common numeric types to int. Returns 0 for nil or unsupported types.
func ToInt(v any) int {
	switch val := v.(type) {
	case int:
		return val
	case int64:
		n, _ := AsWholeInt(val)
		return n
	case int32:
		return int(val)
	case float64:
		limit := math.Ldexp(1, strconv.IntSize-1)
		if math.IsNaN(val) || math.IsInf(val, 0) || val < -limit || val >= limit {
			return 0
		}
		return int(val)
	case float32:
		return ToInt(float64(val))
	case int16:
		return int(val)
	case int8:
		return int(val)
	case json.Number:
		return textToInt(val.String())
	case string:
		return textToInt(val)
	default:
		return 0
	}
}

// textToInt reads a number written as text: a NUMERIC column comes as "5.00",
// which counts as 5 like the float64 does.
func textToInt(text string) int {
	text = strings.TrimSpace(text)
	if i, err := strconv.ParseInt(text, 10, 64); err == nil {
		n, _ := AsWholeInt(i)
		return n
	}
	f, _ := AsFloat64(text)
	return ToInt(f)
}

// AsWholeInt accepts int, int64, and whole float64 values. Fractional floats are rejected.
func AsWholeInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		if int64(int(n)) != n {
			return 0, false
		}
		return int(n), true
	case float64:
		limit := math.Ldexp(1, strconv.IntSize-1)
		if math.Trunc(n) != n || n < -limit || n >= limit {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}

// AsWholeInt64 accepts whole integers from JSON maps. Fractional floats and
// unparsable strings are rejected. A missing value is not a number.
func AsWholeInt64(v any) (int64, bool) {
	if v == nil {
		return 0, false
	}
	switch val := v.(type) {
	case int:
		return int64(val), true
	case int64:
		return val, true
	case int32:
		return int64(val), true
	case float64:
		if math.Trunc(val) != val || val < math.MinInt64 || val >= -float64(math.MinInt64) {
			return 0, false
		}
		return int64(val), true
	case float32:
		return AsWholeInt64(float64(val))
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return i, true
		}
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
			return i, true
		}
	}
	return 0, false
}

// StringifyID coerces entity IDs from JSON (string, number, json.Number) to a canonical string for map lookups.
// crud.Stringify only accepts strings; numeric IDs and UUIDs decoded as non-strings would otherwise break $in loads.
func StringifyID(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		if x == math.Trunc(x) && x >= -9e15 && x <= 9e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return StringifyID(float64(x))
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case json.Number:
		return strings.TrimSpace(x.String())
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
}

// ToBool converts common truthy types to bool. Handles bool, string
// ("true"/"1"), and numeric (non-zero) values. Returns false for nil or
// unsupported types.
func ToBool(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		val = strings.ToLower(strings.TrimSpace(val))
		return val == "true" || val == "1" || val == "yes"
	case float64:
		return !math.IsNaN(val) && !math.IsInf(val, 0) && val != 0
	case float32:
		return ToBool(float64(val))
	case int:
		return val != 0
	case int64:
		return val != 0
	case int32:
		return val != 0
	case json.Number:
		f, ok := AsFloat64(val)
		return ok && f != 0
	default:
		return false
	}
}

// AsString safely casts v to string, returning "" for any other type.
func AsString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// ToMaps converts a typed slice to []map[string]any via JSON round-trip.
// Optimized to reuse a single encoder/decoder buffer if possible (though standard json doesn't make this easy).
// For now, we at least pre-allocate the output slice correctly.
func ToMaps[T any](items []T) ([]map[string]any, error) {
	if items == nil {
		return nil, nil
	}
	out := make([]map[string]any, 0, len(items))
	for i, it := range items {
		raw, err := json.Marshal(it)
		if err != nil {
			return nil, fmt.Errorf("marshal item %d: %w", i, err)
		}
		m := make(map[string]any)
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("unmarshal item %d: %w", i, err)
		}
		out = append(out, m)
	}
	return out, nil
}

// ExtractItems normalizes payload "items" from slices or JSON text/bytes to []any.
func ExtractItems(v any) []any {
	var data []byte
	switch val := v.(type) {
	case []any:
		return val
	case []map[string]any:
		out := make([]any, len(val))
		for i, m := range val {
			out[i] = m
		}
		return out
	case string:
		data = []byte(val)
	case []byte:
		data = val
	case json.RawMessage:
		data = val
	default:
		return nil
	}
	var items []any
	if json.Unmarshal(data, &items) != nil {
		return nil
	}
	return items
}

// FirstNonNil returns the first value that is not nil and not an empty string.
func FirstNonNil(values ...any) any {
	for _, v := range values {
		switch t := v.(type) {
		case nil:
			continue
		case string:
			if strings.TrimSpace(t) == "" {
				continue
			}
			return t
		default:
			return v
		}
	}
	return nil
}

// CoalesceString returns the first non-empty trimmed string from the provided values.
func CoalesceString(values ...any) string {
	for _, v := range values {
		if s, ok := v.(string); ok {
			trimmed := strings.TrimSpace(s)
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func ParseDate(v string) (time.Time, error) {
	raw := strings.TrimSpace(v)
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty date")
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02",
		"2006-01-02 15:04:05",
	}
	var lastErr error
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, nil
		} else {
			lastErr = err
		}
	}
	return time.Time{}, lastErr
}

// ToSingleMap converts a value to a single map[string]any via JSON round-trip.
func ToSingleMap(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// ToTime converts common time-like types (time.Time, RFC3339 string, unix seconds int64) to time.Time.
func ToTime(v any) time.Time {
	switch val := v.(type) {
	case time.Time:
		return val
	case *time.Time:
		if val != nil {
			return *val
		}
	case string:
		if t, err := ParseDate(val); err == nil {
			return t
		}
	case int64:
		return time.Unix(val, 0)
	case float64:
		return time.Unix(int64(val), 0)
	}
	return time.Time{}
}

// ToStruct converts any value (usually a map[string]any) to a target struct via JSON round-trip.
func ToStruct(v any, target any) error {
	if v == nil {
		return fmt.Errorf("nil source")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

// ToStructResult is a generic version of ToStruct that returns the typed result.
func ToStructResult[T any](v any) (T, error) {
	var target T
	if v == nil {
		return target, fmt.Errorf("nil source")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return target, err
	}
	err = json.Unmarshal(raw, &target)
	return target, err
}

// NullIfEmpty returns nil for an empty string so SQL binds NULL.
func NullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// NullIfEmptyBytes returns nil for an empty byte or JSON payload so SQL binds NULL.
func NullIfEmptyBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}
