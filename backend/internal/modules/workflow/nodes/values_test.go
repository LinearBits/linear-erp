package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestToNumber(t *testing.T) {
	accepted := []struct {
		input any
		want  float64
	}{
		{12.5, 12.5},
		{float32(1.5), 1.5},
		// A float32 is the decimal it was made from, not its bits widened.
		{float32(12.34), 12.34},
		{float32(0.1), 0.1},
		{float32(math.MaxFloat32), 3.4028235e38},
		{7, 7},
		{int8(-3), -3},
		{int64(1 << 40), 1 << 40},
		{uint16(9), 9},
		{uint64(12), 12},
		{json.Number("45.67"), 45.67},
		{"12.5", 12.5},
		{"  12.5\n", 12.5},
		{"-3", -3},
		{"+3", 3},
		{".5", 0.5},
		{"5.", 5},
		{"1e3", 1000},
		{"1.5E-2", 0.015},
		{"00123", 123},
		{time.Duration(5), 5},
	}
	for _, tc := range accepted {
		if got, ok := ToNumber(tc.input); !ok || got != tc.want {
			t.Errorf("ToNumber(%#v) = %v, %v; want %v", tc.input, got, ok, tc.want)
		}
	}
	rejected := []any{
		nil, true, false, "", "  ", "abc", "12abc", "1,000", "1_000", "0x10", "0x1p4", "1e", "--1",
		"NaN", "nan", "Inf", "+Inf", "-inf", "Infinity", "1e999",
		math.NaN(), math.Inf(1), math.Inf(-1), float32(math.Inf(1)), float32(math.NaN()),
		json.Number("NaN"), json.Number("abc"),
		[]any{1.0}, map[string]any{}, struct{}{},
	}
	for _, input := range rejected {
		if got, ok := ToNumber(input); ok {
			t.Errorf("ToNumber(%#v) = %v, want it rejected", input, got)
		}
	}
}

func TestToInt(t *testing.T) {
	for input, want := range map[any]int{3.0: 3, "42": 42, -7: -7, "1e3": 1000, float64(1 << 53): 1 << 53} {
		if got, ok := ToInt(input); !ok || got != want {
			t.Errorf("ToInt(%#v) = %d, %v; want %d", input, got, ok, want)
		}
	}
	for _, input := range []any{1.5, "1.5", "abc", nil, true, 1e300, math.Inf(1), float64(1<<53) * 4} {
		if got, ok := ToInt(input); ok {
			t.Errorf("ToInt(%#v) = %d, want it rejected", input, got)
		}
	}
}

func TestToBool(t *testing.T) {
	for input, want := range map[any]bool{
		true: true, false: false, "true": true, " TRUE ": true, "False": false, "yes": true, "no": false,
		"y": true, "n": false, "t": true, "f": false, "1": true, "0": false, 1.0: true, 0.0: false, 5: true,
	} {
		if got, ok := ToBool(input); !ok || got != want {
			t.Errorf("ToBool(%#v) = %v, %v; want %v", input, got, ok, want)
		}
	}
	for _, input := range []any{nil, "", "maybe", "2", []any{}, map[string]any{}} {
		if got, ok := ToBool(input); ok {
			t.Errorf("ToBool(%#v) = %v, want it rejected", input, got)
		}
	}
}

func TestToString(t *testing.T) {
	for _, tc := range []struct {
		input any
		want  string
	}{
		{"hello", "hello"}, {"", ""}, {true, "true"}, {false, "false"},
		{42.0, "42"}, {1234567.0, "1234567"}, {7, "7"}, {uint8(3), "3"}, {json.Number("1.50"), "1.5"},
		{int64(-9007199254740993), "-9007199254740993"}, {json.Number("1e3"), "1000"},
	} {
		if got, ok := ToString(tc.input); !ok || got != tc.want {
			t.Errorf("ToString(%#v) = %q, %v; want %q", tc.input, got, ok, tc.want)
		}
	}
	for _, input := range []any{nil, []any{"a"}, map[string]any{"a": 1.0}, math.NaN()} {
		if got, ok := ToString(input); ok {
			t.Errorf("ToString(%#v) = %q, want it rejected", input, got)
		}
	}
}

// Every JSON number is a float64, and Go's default formatting switches to an
// exponent at 21 significant digits *or* at 1e6 for %v: a quantity of 1234567
// used to reach emails, CSV files and ERP fields as "1.234567e+06".
func TestFormatNumber(t *testing.T) {
	for _, tc := range []struct {
		input float64
		want  string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{123, "123"},
		{123.45, "123.45"},
		{-0.5, "-0.5"},
		{1e6, "1000000"},
		{1234567, "1234567"},
		{1234567.89, "1234567.89"},
		{1703500200000, "1703500200000"},
		{9.3e18, "9300000000000000000"},
		{-9.3e18, "-9300000000000000000"},
		{1e20, "100000000000000000000"},
		{1e-7, "0.0000001"},
		{0.00001234, "0.00001234"},
		{0.30000000000000004, "0.30000000000000004"},
		{1e21, "1e+21"},
		{-1.5e300, "-1.5e+300"},
		{1e-21, "0.000000000000000000001"},
		{1e-22, "1e-22"},
	} {
		if got := FormatNumber(tc.input); got != tc.want {
			t.Errorf("FormatNumber(%v) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestTypeName(t *testing.T) {
	for _, tc := range []struct {
		input any
		want  string
	}{
		{nil, "null"}, {true, "boolean"}, {"x", "string"}, {1.5, "number"}, {7, "number"},
		{json.Number("1"), "number"}, {math.NaN(), "number"},
		{[]any{}, "array"}, {[]string{"a"}, "array"},
		{map[string]any{}, "object"}, {map[string]string{}, "object"}, {struct{}{}, "object"},
	} {
		if got := TypeName(tc.input); got != tc.want {
			t.Errorf("TypeName(%#v) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestEncodeJSON(t *testing.T) {
	compact, err := EncodeJSON(map[string]any{"a": "<b> & c", "n": 1234567.0}, false)
	if err != nil || compact != `{"a":"<b> & c","n":1234567}` {
		t.Fatalf("EncodeJSON = %q, %v", compact, err)
	}
	indented, err := EncodeJSON([]any{1.0}, true)
	if err != nil || indented != "[\n  1\n]" {
		t.Fatalf("EncodeJSON indented = %q, %v", indented, err)
	}
	if _, err := EncodeJSON(math.NaN(), false); err == nil {
		t.Fatal("EncodeJSON accepted NaN")
	}
}

type row struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

// Typed Go values in a node's outputs are not what a downstream node expects:
// a []string is not a []any, an int is not a float64. Normalizing gives every
// node the shapes a stored and reloaded run would hold.
func TestNormalizeValue(t *testing.T) {
	when := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	tests := []struct {
		name  string
		input any
		want  any
	}{
		{"strings", []string{"a", "b"}, []any{"a", "b"}},
		{"empty strings", []string{}, []any{}},
		{"int", 3, 3.0},
		{"int64", int64(9), 9.0},
		{"uint8", uint8(4), 4.0},
		{"float32", float32(0.5), 0.5},
		{"float32 without a binary fraction", float32(12.34), 12.34},
		{"json number", json.Number("2.5"), 2.5},
		{"raw message", json.RawMessage(`[{"title":"x","score":0.5}]`), []any{map[string]any{"title": "x", "score": 0.5}}},
		{"objects", []map[string]any{{"a": 1}}, []any{map[string]any{"a": 1.0}}},
		{"string map", map[string]string{"k": "v"}, map[string]any{"k": "v"}},
		{"struct", row{Name: "Ada", Qty: 2}, map[string]any{"name": "Ada", "qty": 2.0}},
		{"struct pointer", &row{Name: "Ada"}, map[string]any{"name": "Ada", "qty": 0.0}},
		{"time", when, "2024-01-15T10:30:00Z"},
		{"nested", map[string]any{"list": []any{1, []string{"x"}}, "n": int32(5)}, map[string]any{"list": []any{1.0, []any{"x"}}, "n": 5.0}},
		{"floats", []float64{1, 2}, []any{1.0, 2.0}},
		{"nil slice", []string(nil), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeValue(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("NormalizeValue(%#v) = %#v, want %#v", tc.input, got, tc.want)
			}
			if problem := JSONShapeProblem(got); problem != "" {
				t.Fatalf("the normalized value is still not plain JSON: %s", problem)
			}
		})
	}
}

func TestNormalizeValueLeavesPlainValuesAlone(t *testing.T) {
	plain := map[string]any{"a": []any{1.0, "x", nil, map[string]any{"b": true}}}
	got := NormalizeValue(plain).(map[string]any)
	if reflect.ValueOf(got).Pointer() != reflect.ValueOf(plain).Pointer() {
		t.Fatal("a value that is already plain JSON was copied")
	}
	mixed := map[string]any{"keep": plain, "fix": 1}
	normalized := NormalizeValue(mixed).(map[string]any)
	if mixed["fix"] != 1 {
		t.Fatal("NormalizeValue modified its input")
	}
	if normalized["fix"] != 1.0 {
		t.Fatalf("fix = %#v", normalized["fix"])
	}
	if reflect.ValueOf(normalized["keep"]).Pointer() != reflect.ValueOf(plain).Pointer() {
		t.Fatal("an untouched branch was copied")
	}
	raw := []byte{1, 2, 3}
	if kept, ok := NormalizeValue(raw).([]byte); !ok || &kept[0] != &raw[0] {
		t.Fatal("raw bytes must be passed through")
	}
	for _, unstorable := range []any{math.NaN(), math.Inf(1)} {
		if _, isFloat := NormalizeValue(unstorable).(float64); !isFloat {
			t.Fatalf("NormalizeValue(%v) must hand the value back for the caller to report", unstorable)
		}
	}
}

func TestNormalizeOutputs(t *testing.T) {
	got := NormalizeOutputs(map[string]any{"matches": []string{"a"}, "count": 1})
	want := map[string]any{"matches": []any{"a"}, "count": 1.0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizeOutputs = %#v, want %#v", got, want)
	}
	if NormalizeOutputs(nil) != nil {
		t.Fatal("NormalizeOutputs(nil) must stay nil")
	}
}

func TestJSONShapeProblem(t *testing.T) {
	if problem := JSONShapeProblem(map[string]any{"a": []any{1.0, "x", nil, true}}); problem != "" {
		t.Fatalf("plain JSON reported as %q", problem)
	}
	for input, want := range map[string]any{
		"$.a[1]: []string is not a plain JSON value": map[string]any{"a": []any{1.0, []string{"x"}}},
		"$.n: int is not a plain JSON value":         map[string]any{"n": 1},
		"$[0]: not a finite number":                  []any{math.NaN()},
	} {
		if got := JSONShapeProblem(want); got != input {
			t.Errorf("JSONShapeProblem(%#v) = %q, want %q", want, got, input)
		}
	}
}

func TestProgressStopsWhenTheContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	progress := NewProgress(ctx)
	for range 5000 {
		if err := progress.Step(); err != nil {
			t.Fatalf("Step failed before cancellation: %v", err)
		}
	}
	cancel()
	var err error
	for range 2 * cancelCheckInterval {
		if err = progress.Step(); err != nil {
			break
		}
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Step after cancellation = %v, want context.Canceled", err)
	}
	// Nodes run directly, outside the executor, have no context.
	var none context.Context
	if err := NewProgress(none).Step(); err != nil {
		t.Fatalf("a nil context must never cancel: %v", err)
	}
}

func TestRoundHalfAway(t *testing.T) {
	tests := []struct {
		n        float64
		decimals int
		want     float64
	}{
		{2.5, 0, 3}, {-2.5, 0, -3}, {0.125, 2, 0.13}, {2.345, 2, 2.35},
		// Halves that scaling by a power of ten rounds the wrong way.
		{1.005, 2, 1.01}, {-1.005, 2, -1.01}, {39.995, 2, 40}, {0.285, 2, 0.29}, {1.0005, 3, 1.001},
		{1234, -2, 1200}, {1250, -2, 1300}, {-1250, -2, -1300},
		{1e300, 2, 1e300}, {12.5, 2000, 12.5}, {12.5, -2000, 0},
		{math.Inf(1), 2, math.Inf(1)},
	}
	for _, tc := range tests {
		if got := RoundHalfAway(tc.n, tc.decimals); got != tc.want {
			t.Errorf("RoundHalfAway(%v, %d) = %v, want %v", tc.n, tc.decimals, got, tc.want)
		}
	}
	if got := RoundHalfAway(-0.004, 2); got != 0 || math.Signbit(got) {
		t.Errorf("RoundHalfAway(-0.004, 2) = %v, want 0 without a sign", got)
	}
	if got := RoundHalfAway(math.NaN(), 2); !math.IsNaN(got) {
		t.Errorf("RoundHalfAway(NaN, 2) = %v, want NaN", got)
	}
}
