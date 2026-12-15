package nodes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Values travel between nodes in the shapes encoding/json decodes into:
// map[string]any, []any, float64, string, bool and nil. The To* helpers read a
// scalar out of a node input and report whether the input really held one;
// NormalizeValue turns any other Go value into those shapes.

// decimalText is the only number syntax text inputs may use: an optional sign,
// digits with an optional fraction, and an optional exponent. Hexadecimal
// floats, digit separators, "Inf" and "NaN" are text, not numbers.
var decimalText = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// maxExactInt is the largest magnitude a float64 holds without losing integer
// precision (2^53).
const maxExactInt = 1 << 53

// ToNumber converts a node input to a finite number. Every Go numeric kind,
// json.Number and decimal text such as " 12.5 " or "1e3" are numbers; booleans,
// empty text and anything that would be NaN or infinite are not.
func ToNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return finite(n)
	case int:
		return float64(n), true
	case string:
		return parseDecimal(n)
	case json.Number:
		return parseDecimal(n.String())
	case nil, bool:
		return 0, false
	}
	rv := reflect.ValueOf(v)
	switch {
	case rv.CanInt():
		return float64(rv.Int()), true
	case rv.CanUint():
		return float64(rv.Uint()), true
	case rv.Kind() == reflect.Float32:
		return fromFloat32(rv.Float())
	case rv.CanFloat():
		return finite(rv.Float())
	default:
		return 0, false
	}
}

// fromFloat32 reads a float32 as the decimal number it was made from: 12.34,
// not the 12.34000015258789 its bits spell once widened to 64. That is also
// the number it becomes when it is stored as JSON and read back.
func fromFloat32(widened float64) (float64, bool) {
	f, err := strconv.ParseFloat(strconv.FormatFloat(widened, 'g', -1, 32), 64)
	if err != nil {
		return 0, false
	}
	return finite(f)
}

func parseDecimal(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	if !decimalText.MatchString(text) {
		return 0, false
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return finite(f)
}

func finite(f float64) (float64, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// ToInt converts a node input to a whole number. Fractions and magnitudes a
// float64 cannot hold exactly are rejected rather than rounded.
func ToInt(v any) (int, bool) {
	n, ok := ToNumber(v)
	if !ok || n != math.Trunc(n) || math.Abs(n) > maxExactInt {
		return 0, false
	}
	return int(n), true
}

// ToBool converts a node input to a boolean: a bool, a number (zero is false)
// or one of the words true/false, yes/no, y/n, t/f, 1/0 in any letter case.
func ToBool(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case string:
		switch strings.ToLower(strings.TrimSpace(b)) {
		case "true", "1", "yes", "y", "t":
			return true, true
		case "false", "0", "no", "n", "f":
			return false, true
		}
		return false, false
	}
	if n, ok := ToNumber(v); ok {
		return n != 0, true
	}
	return false, false
}

// ToString converts a scalar node input to text: text itself, a number in
// plain decimal notation, or true/false. Null, objects and arrays are not
// scalars; CoerceString renders those. Go integers are written digit for
// digit, so a 64-bit identifier keeps every digit.
func ToString(v any) (string, bool) {
	switch s := v.(type) {
	case string:
		return s, true
	case bool:
		return strconv.FormatBool(s), true
	case nil:
		return "", false
	case json.Number:
		if _, err := strconv.ParseInt(s.String(), 10, 64); err == nil {
			return s.String(), true
		}
	}
	switch rv := reflect.ValueOf(v); {
	case rv.CanInt():
		return strconv.FormatInt(rv.Int(), 10), true
	case rv.CanUint():
		return strconv.FormatUint(rv.Uint(), 10), true
	}
	if n, ok := ToNumber(v); ok {
		return FormatNumber(n), true
	}
	return "", false
}

// TypeName names the JSON type of a value for error messages and the
// json-typeof node: "null", "boolean", "number", "string", "array" or
// "object".
func TypeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	if _, isJSONNumber := v.(json.Number); isJSONNumber {
		return "number"
	}
	switch rv := reflect.ValueOf(v); {
	case rv.CanInt(), rv.CanUint(), rv.CanFloat():
		return "number"
	case rv.Kind() == reflect.Slice, rv.Kind() == reflect.Array:
		return "array"
	default:
		return "object"
	}
}

// FormatNumber writes a number the way people write it: whole numbers without
// a fraction, fractions with the fewest digits that read back as the same
// value, and no exponent ("1234567.89", never "1.23456789e+06"). Only
// magnitudes of 1e21 and above, or below 1e-21, fall back to exponent notation
// so the text stays short.
func FormatNumber(f float64) string {
	if f == 0 {
		return "0"
	}
	if abs := math.Abs(f); abs >= 1e21 || abs < 1e-21 {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// maxRoundingDecimals is past every decimal place a float64 can hold: a number
// rounded to more places is itself, and one rounded to that many places in
// front of the decimal point is zero.
const maxRoundingDecimals = 1100

// RoundHalfAway rounds n to the given number of decimals, halves away from
// zero; a negative count rounds in front of the decimal point (-2 rounds to
// hundreds). The half is decided on the digits n is written with, the way
// money is rounded: 1.005 becomes 1.01, although the float64 nearest to 1.005
// lies just below it and scaling it by 100 would round it down. A result of
// zero is never negative.
func RoundHalfAway(n float64, decimals int) float64 {
	if decimals < -maxRoundingDecimals {
		return 0
	}
	exact, ok := new(big.Rat).SetString(strconv.FormatFloat(n, 'f', -1, 64))
	if !ok || decimals > maxRoundingDecimals {
		return n // not finite, or nothing to round
	}
	magnitude := decimals
	if magnitude < 0 {
		magnitude = -magnitude
	}
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(magnitude)), nil))
	if decimals < 0 {
		scale.Inv(scale)
	}
	half := big.NewRat(1, 2)
	if exact.Sign() < 0 {
		half.Neg(half)
	}
	scaled := exact.Mul(exact, scale)
	scaled.Add(scaled, half)
	// Quo truncates toward zero, which after adding the half rounds it away.
	whole := new(big.Int).Quo(scaled.Num(), scaled.Denom())
	rounded, _ := new(big.Rat).Quo(new(big.Rat).SetInt(whole), scale).Float64()
	return rounded + 0 // -0 + 0 is +0
}

// EncodeJSON writes v as JSON text, optionally indented by two spaces. The
// characters <, > and & are kept as they are because the text usually ends up
// in a message or a request body rather than in HTML.
func EncodeJSON(v any, indent bool) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("encode JSON: %w", err)
	}
	return string(bytes.TrimRight(buf.Bytes(), "\n")), nil
}

// NormalizeOutputs returns outputs with every value in plain JSON shape, so a
// node that built its result from typed Go values ([]string, int, structs,
// json.RawMessage) hands downstream nodes the same thing a reloaded run would.
func NormalizeOutputs(outputs map[string]any) map[string]any {
	normalized, _ := NormalizeValue(outputs).(map[string]any)
	return normalized
}

// NormalizeValue converts v to the plain JSON shapes: map[string]any, []any,
// float64, string, bool and nil. Values already in that shape are returned
// as they are, without copying. Every number becomes a float64, exactly as it
// would after being stored and read back, so integers beyond 2^53 lose their
// last digits; identifiers of that size belong in text. Raw bytes stay raw
// bytes: they are binary payloads, not JSON. A value JSON cannot represent
// (NaN, a channel) is returned unchanged for the caller to report.
func NormalizeValue(v any) any {
	normalized, _ := normalize(v)
	return normalized
}

// normalize returns v in plain JSON shape and whether that differs from v.
func normalize(v any) (any, bool) {
	switch x := v.(type) {
	case nil, string, bool, float64, []byte:
		return v, false
	case map[string]any:
		return normalizeObject(x)
	case []any:
		return normalizeArray(x)
	case json.RawMessage:
		return decodeJSON(x, v)
	case json.Number:
		if n, ok := ToNumber(x); ok {
			return n, true
		}
		return x.String(), true
	case time.Time:
		return x.Format(time.RFC3339Nano), true
	}
	if rv := reflect.ValueOf(v); rv.CanInt() || rv.CanUint() || rv.CanFloat() {
		if n, ok := ToNumber(v); ok {
			return n, true
		}
		return v, false
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return v, false
	}
	return decodeJSON(encoded, v)
}

func normalizeObject(object map[string]any) (any, bool) {
	var copied map[string]any
	for key, item := range object {
		normalized, changed := normalize(item)
		if !changed {
			continue
		}
		if copied == nil {
			copied = make(map[string]any, len(object))
			for k, existing := range object {
				copied[k] = existing
			}
		}
		copied[key] = normalized
	}
	if copied == nil {
		return object, false
	}
	return copied, true
}

func normalizeArray(array []any) (any, bool) {
	var copied []any
	for i, item := range array {
		normalized, changed := normalize(item)
		if !changed {
			continue
		}
		if copied == nil {
			copied = make([]any, len(array))
			copy(copied, array)
		}
		copied[i] = normalized
	}
	if copied == nil {
		return array, false
	}
	return copied, true
}

func decodeJSON(encoded []byte, fallback any) (any, bool) {
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return fallback, false
	}
	return decoded, true
}

// JSONShapeProblem describes the first value inside v that is not a plain JSON
// shape or is a non-finite number, as "path: problem"; it is empty when v is
// clean. Tests use it to hold node outputs to the contract.
func JSONShapeProblem(v any) string {
	return shapeProblem(v, "$")
}

func shapeProblem(v any, path string) string {
	switch x := v.(type) {
	case nil, string, bool:
		return ""
	case float64:
		if _, ok := finite(x); !ok {
			return path + ": not a finite number"
		}
		return ""
	case map[string]any:
		for key, item := range x {
			if problem := shapeProblem(item, path+"."+key); problem != "" {
				return problem
			}
		}
		return ""
	case []any:
		for i, item := range x {
			if problem := shapeProblem(item, path+"["+strconv.Itoa(i)+"]"); problem != "" {
				return problem
			}
		}
		return ""
	default:
		return fmt.Sprintf("%s: %T is not a plain JSON value", path, v)
	}
}
