package conv

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"
)

func TestAsFloat64RejectsNonFiniteValues(t *testing.T) {
	for _, input := range []any{
		math.NaN(), math.Inf(1), math.Inf(-1), float32(math.Inf(1)),
		"NaN", "Infinity", "-Inf", json.Number("NaN"), json.Number("1e999"),
	} {
		if value, ok := AsFloat64(input); ok || value != 0 {
			t.Errorf("AsFloat64(%v) = %v, %v; want 0, false", input, value, ok)
		}
		if value := ToFloat64(input); value != 0 {
			t.Errorf("ToFloat64(%v) = %v; want 0", input, value)
		}
	}
}

func TestWholeIntegerConversionsRejectOverflow(t *testing.T) {
	for _, input := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.MaxFloat64, math.Exp2(63), math.Nextafter(-math.Exp2(63), math.Inf(-1))} {
		if value, ok := AsWholeInt(input); ok || value != 0 {
			t.Errorf("AsWholeInt(%v) = %v, %v; want 0, false", input, value, ok)
		}
		if value, ok := AsWholeInt64(input); ok || value != 0 {
			t.Errorf("AsWholeInt64(%v) = %v, %v; want 0, false", input, value, ok)
		}
	}
	for _, input := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), math.MaxFloat32, -math.MaxFloat32, float32(math.Exp2(63)), math.Nextafter32(-float32(math.Exp2(63)), float32(math.Inf(-1)))} {
		if value, ok := AsWholeInt64(input); ok || value != 0 {
			t.Errorf("AsWholeInt64(float32(%v)) = %v, %v; want 0, false", input, value, ok)
		}
	}
	for _, input := range []float64{-math.Exp2(63), math.Nextafter(math.Exp2(63), 0), -1, 0, 1} {
		if value, ok := AsWholeInt64(input); !ok || value != int64(input) {
			t.Errorf("AsWholeInt64(%v) = %v, %v; want valid integer", input, value, ok)
		}
	}
	maxIntExclusive := math.Exp2(strconv.IntSize - 1)
	if _, ok := AsWholeInt(maxIntExclusive); ok {
		t.Fatal("AsWholeInt accepted platform int overflow")
	}
	if _, ok := AsWholeInt(-maxIntExclusive); !ok {
		t.Fatal("AsWholeInt rejected platform minimum int")
	}
}
