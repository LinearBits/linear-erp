package conv

import (
	"encoding/json"
	"math"
	"testing"
)

func TestToFloat64(t *testing.T) {
	if v := ToFloat64(float64(3.5)); v != 3.5 {
		t.Fatalf("float64: %v", v)
	}
	if v := ToFloat64(float32(2)); v != 2 {
		t.Fatalf("float32: %v", v)
	}
	if v := ToFloat64(7); v != 7 {
		t.Fatalf("int: %v", v)
	}
	if v := ToFloat64(int64(9)); v != 9 {
		t.Fatalf("int64: %v", v)
	}
	if v := ToFloat64(int16(3)); v != 3 {
		t.Fatalf("int16: %v", v)
	}
	if v := ToFloat64(uint(4)); v != 4 {
		t.Fatalf("uint: %v", v)
	}
	if v := ToFloat64(json.Number("1.25")); v != 1.25 {
		t.Fatalf("json.Number: %v", v)
	}
	if v := ToFloat64("nope"); v != 0 {
		t.Fatalf("unsupported: %v", v)
	}
	if v := ToFloat64("10.5"); v != 10.5 {
		t.Fatalf("string decimal: %v", v)
	}
	if v := ToFloat64(`"10.5"`); v != 10.5 {
		t.Fatalf("quoted string decimal: %v", v)
	}
	if v := ToFloat64(` " 10.5 " `); v != 10.5 {
		t.Fatalf("quoted padded string decimal: %v", v)
	}
}

func TestAsFloat64(t *testing.T) {
	if got, ok := AsFloat64("12.5"); !ok || got != 12.5 {
		t.Fatalf("valid string got %v, %v", got, ok)
	}
	if got, ok := AsFloat64("bad"); ok || got != 0 {
		t.Fatalf("invalid string got %v, %v", got, ok)
	}
	if got, ok := AsFloat64(nil); ok || got != 0 {
		t.Fatalf("nil got %v, %v", got, ok)
	}
}

func TestStringifyID(t *testing.T) {
	if StringifyID("  uuid-1  ") != "uuid-1" {
		t.Fatal("string")
	}
	if StringifyID(float64(42)) != "42" {
		t.Fatal("float64 int")
	}
	if StringifyID(json.Number("99")) != "99" {
		t.Fatal("json.Number")
	}
	if StringifyID(nil) != "" {
		t.Fatal("nil")
	}
	if StringifyID(math.MaxFloat64) == "" {
		t.Fatal("non-integer float")
	}
}

func TestToBool(t *testing.T) {
	if !ToBool(true) {
		t.Fatal()
	}
	if ToBool(false) {
		t.Fatal()
	}
	if !ToBool("true") || !ToBool("1") || !ToBool("yes") {
		t.Fatal("string truthy")
	}
	if ToBool("false") {
		t.Fatal()
	}
	if !ToBool(1.0) || ToBool(0.0) {
		t.Fatal("float64")
	}
	if !ToBool(json.Number("2")) {
		t.Fatal("json.Number")
	}
	if ToBool("x") {
		t.Fatal()
	}
}

func TestAsString(t *testing.T) {
	if AsString("a") != "a" || AsString(1) != "" {
		t.Fatal()
	}
}

func TestToMaps(t *testing.T) {
	type row struct {
		Name string `json:"name"`
	}
	out, err := ToMaps([]row{{Name: "a"}})
	if err != nil || len(out) != 1 || out[0]["name"] != "a" {
		t.Fatalf("ToMaps: %v %v", out, err)
	}
}

func TestExtractItems(t *testing.T) {
	a := []any{1, 2}
	if got := ExtractItems(a); len(got) != 2 {
		t.Fatal()
	}
	if got := ExtractItems([]map[string]any{{"a": 1}}); len(got) != 1 {
		t.Fatal()
	}
	if got := ExtractItems(`[3,4]`); len(got) != 2 {
		t.Fatal()
	}
	if got := ExtractItems(json.RawMessage(`[5]`)); len(got) != 1 {
		t.Fatal()
	}
	if got := ExtractItems([]byte(`[6]`)); len(got) != 1 || got[0] != float64(6) {
		t.Fatalf("database JSON bytes = %v", got)
	}
	if got := ExtractItems(123); got != nil {
		t.Fatal()
	}
}

func TestAsWholeInt(t *testing.T) {
	if n, ok := AsWholeInt(int64(3)); !ok || n != 3 {
		t.Fatalf("int64 = %v %v", n, ok)
	}
	if n, ok := AsWholeInt(4.0); !ok || n != 4 {
		t.Fatalf("float = %v %v", n, ok)
	}
	if _, ok := AsWholeInt(1.5); ok {
		t.Fatal("expected fractional float to fail")
	}
	if _, ok := AsWholeInt("3"); ok {
		t.Fatal("expected a string to fail")
	}
}

func TestAsWholeInt64(t *testing.T) {
	if n, ok := AsWholeInt64(int32(4)); !ok || n != 4 {
		t.Fatalf("int32 = %v %v", n, ok)
	}
	if n, ok := AsWholeInt64(json.Number("8")); !ok || n != 8 {
		t.Fatalf("number = %v %v", n, ok)
	}
	if n, ok := AsWholeInt64(" 12 "); !ok || n != 12 {
		t.Fatalf("string = %v %v", n, ok)
	}
	if _, ok := AsWholeInt64(nil); ok {
		t.Fatal("expected nil to fail")
	}
	if _, ok := AsWholeInt64(1.5); ok {
		t.Fatal("expected fractional float to fail")
	}
	if _, ok := AsWholeInt64("nope"); ok {
		t.Fatal("expected an invalid string to fail")
	}
}

func TestNullIfEmpty(t *testing.T) {
	if NullIfEmpty("") != nil || NullIfEmpty("x") != "x" {
		t.Fatal("empty string should be nil")
	}
	if NullIfEmptyBytes(nil) != nil || NullIfEmptyBytes([]byte{}) != nil {
		t.Fatal("empty bytes should be nil")
	}
	if got := NullIfEmptyBytes([]byte(`{}`)); string(got.([]byte)) != "{}" {
		t.Fatalf("bytes = %v", got)
	}
}

// A NUMERIC column read as text ("5.00") and a smallint count as the number
// they hold, as the float64 of the same value does.
func TestToIntReadsDecimalTextAndSmallIntegers(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want int
	}{
		{"5.00", 5}, {" 12 ", 12}, {"-3.0", -3}, {json.Number("7.0"), 7}, {json.Number("1e2"), 100},
		{int16(9), 9}, {int8(-2), -2}, {"9007199254740993", 9007199254740993}, {"", 0}, {"abc", 0}, {"1e400", 0},
	} {
		if got := ToInt(tc.in); got != tc.want {
			t.Errorf("ToInt(%#v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
