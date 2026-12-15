package entitypolicy

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// sameFieldValue reports whether a patch value leaves a stored value as it is.
// The comparison is exact except for the forms a stored value is echoed in:
//   - null as a blank string;
//   - a number as another number type or a numeric string ("50.00" for 50),
//     compared by exact decimal value; two strings are compared as text;
//   - a bool as "true" or "false";
//   - a date as the calendar day of a timestamp (see asDay); two timestamps
//     are the same instant at millisecond resolution, the browser's;
//   - a JSON document as its text or any Go value it decodes to, compared
//     key by key and item by item with the same rules for numbers and bools.
func sameFieldValue(a, b any) bool {
	a, b = jsonTextValue(a), jsonTextValue(b)
	if a == nil || b == nil {
		return isBlank(a) && isBlank(b)
	}
	if da, timedA, ok := asDay(a); ok {
		if db, timedB, ok := asDay(b); ok {
			if timedA && timedB {
				return da.Truncate(time.Millisecond).Equal(db.Truncate(time.Millisecond))
			}
			return da.Format(time.DateOnly) == db.Format(time.DateOnly)
		}
	}
	return sameJSONValue(a, b)
}

// asDay reads a stored date/timestamp or a form's date string, so a form
// echoing "2026-09-01" matches the stored value. timed reports a value that
// carries a time. A date is compared with the day a timed value is written
// with: the database renders a timestamp in its session's zone and stores a
// date in a timestamp column as midnight in that zone, so that day is the one
// a date-only write keeps.
func asDay(v any) (day time.Time, timed, ok bool) {
	switch x := v.(type) {
	case time.Time:
		return x, true, true
	case string:
		x = strings.TrimSpace(x)
		if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
			return t, true, true
		}
		if len(x) == len(time.DateOnly) {
			if t, err := time.Parse(time.DateOnly, x); err == nil {
				return t, false, true
			}
		}
	}
	return time.Time{}, false, false
}

func isBlank(v any) bool {
	s, isString := v.(string)
	return v == nil || isString && strings.TrimSpace(s) == ""
}

// jsonTextValue decodes JSON bytes (json.RawMessage, []byte); other values
// are returned as they are. Bytes that are not JSON are compared as text.
func jsonTextValue(v any) any {
	var raw []byte
	switch x := v.(type) {
	case json.RawMessage:
		raw = x
	case []byte:
		raw = x
	default:
		return v
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if decoded, ok := decodeJSON(raw); ok {
		return decoded
	}
	return string(raw)
}

func decodeJSON(raw []byte) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil || dec.More() {
		return nil, false
	}
	return out, true
}

// plainJSON is v in the JSON data model: nil, bool, string, a number,
// map[string]any or []any. Other Go values (typed slices, structs, decimals,
// times) take the form they are written to JSON in.
func plainJSON(v any) any {
	switch v.(type) {
	case nil, bool, string, map[string]any, []any, json.Number,
		float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return v
	case json.RawMessage, []byte:
		return jsonTextValue(v)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	if decoded, ok := decodeJSON(raw); ok {
		return decoded
	}
	return v
}

// documentOf decodes a string holding a JSON object or array, for comparing
// it with a decoded document.
func documentOf(v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed[0] != '{' && trimmed[0] != '[' {
		return v
	}
	if decoded, ok := decodeJSON([]byte(trimmed)); ok {
		return decoded
	}
	return v
}

func sameJSONValue(a, b any) bool {
	a, b = plainJSON(a), plainJSON(b)
	if isDocument(b) && !isDocument(a) {
		a, b = b, a
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case map[string]any:
		y, ok := documentOf(b).(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, present := y[k]
			if !present || !sameJSONValue(v, w) {
				return false
			}
		}
		return true
	case []any:
		y, ok := documentOf(b).([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameJSONValue(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	return sameScalar(a, b)
}

func isDocument(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	}
	return false
}

func sameScalar(a, b any) bool {
	if b == nil {
		return false
	}
	sa, aText := a.(string)
	sb, bText := b.(string)
	if aText && bText {
		return sa == sb
	}
	if ba, ok := a.(bool); ok {
		return boolMatches(ba, b)
	}
	if bb, ok := b.(bool); ok {
		return boolMatches(bb, a)
	}
	na, ok := decimalOf(a)
	if !ok {
		return false
	}
	nb, ok := decimalOf(b)
	return ok && na.Equal(nb)
}

func boolMatches(v bool, other any) bool {
	switch x := other.(type) {
	case bool:
		return x == v
	case string:
		return strings.TrimSpace(x) == strconv.FormatBool(v)
	}
	return false
}

// decimalOf reads a number, or a string holding one, as an exact decimal.
func decimalOf(v any) (decimal.Decimal, bool) {
	var text string
	switch x := v.(type) {
	case string:
		text = strings.TrimSpace(x)
	case json.Number:
		text = x.String()
	case float64:
		text = strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		text = strconv.FormatFloat(float64(x), 'g', -1, 32)
	case int:
		return decimal.NewFromInt(int64(x)), true
	case int8:
		return decimal.NewFromInt(int64(x)), true
	case int16:
		return decimal.NewFromInt(int64(x)), true
	case int32:
		return decimal.NewFromInt(int64(x)), true
	case int64:
		return decimal.NewFromInt(x), true
	case uint:
		return decimal.NewFromUint64(uint64(x)), true
	case uint8:
		return decimal.NewFromUint64(uint64(x)), true
	case uint16:
		return decimal.NewFromUint64(uint64(x)), true
	case uint32:
		return decimal.NewFromUint64(uint64(x)), true
	case uint64:
		return decimal.NewFromUint64(x), true
	default:
		return decimal.Decimal{}, false
	}
	d, err := decimal.NewFromString(text)
	return d, err == nil
}
