package expressions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// FormatValue renders an expression result inside text. Numbers are written
// in plain decimal notation (1000000, never 1e+06), null is empty, and
// objects and arrays are written as JSON.
func FormatValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	default:
		return formatJSON(v)
	}
}

// formatJSON encodes v as compact JSON without escaping <, > and &, since the
// text usually ends up in a message or a request body rather than in HTML.
func formatJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return string(bytes.TrimRight(buf.Bytes(), "\n"))
}

// nonFinite reports a NaN or infinite number, which JSON cannot carry.
func nonFinite(v any) bool {
	f, ok := v.(float64)
	return ok && (math.IsNaN(f) || math.IsInf(f, 0))
}
