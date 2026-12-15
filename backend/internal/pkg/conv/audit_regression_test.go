package conv

import (
	"encoding/json"
	"math"
	"testing"
)

func TestToIntInvalidNumbersReturnZero(t *testing.T) {
	for _, value := range []any{math.NaN(), math.Inf(1), math.Inf(-1), math.MaxFloat64, float32(math.Inf(1))} {
		if got := ToInt(value); got != 0 {
			t.Errorf("ToInt(%v) = %d", value, got)
		}
	}
	if got := ToInt(12.9); got != 12 {
		t.Fatalf("valid truncation changed: %d", got)
	}
}

func TestToBoolRejectsNonFiniteAndNormalizesText(t *testing.T) {
	for _, value := range []any{math.NaN(), math.Inf(1), math.Inf(-1), float32(math.NaN()), json.Number("NaN"), json.Number("1e999")} {
		if ToBool(value) {
			t.Errorf("invalid boolean number %v became true", value)
		}
	}
	for _, value := range []string{" TRUE ", " Yes ", " 1 "} {
		if !ToBool(value) {
			t.Errorf("valid boolean %q became false", value)
		}
	}
}
