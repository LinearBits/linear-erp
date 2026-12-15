package workflow

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// goldenMinSuffix marks an expected key that is a lower bound: "final_price_min"
// asserts output "final_price" >= the value.
const goldenMinSuffix = "_min"

// goldenTolerance is the difference below which two amounts are equal: half a
// minor unit, the precision rule outputs are rounded to.
const goldenTolerance = 0.005

// assertGoldenExpected compares a rule output with the expected fields of a
// golden fixture. Every expected field must be present in the output: numbers
// match within goldenTolerance, strings and booleans exactly.
func assertGoldenExpected(name string, expected, output map[string]any) error {
	keys := make([]string, 0, len(expected))
	for key := range expected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := assertGoldenField(key, expected[key], output); err != nil {
			return fmt.Errorf("fixture %q: %w", name, err)
		}
	}
	return nil
}

func assertGoldenField(key string, want any, output map[string]any) error {
	if field, isBound := strings.CutSuffix(key, goldenMinSuffix); isBound {
		if _, literal := output[key]; !literal {
			got, present := output[field]
			if !present || toFloat64(got) < toFloat64(want)-goldenTolerance {
				return fmt.Errorf("expected %s >= %v, got %v", field, want, got)
			}
			return nil
		}
	}
	got, present := output[key]
	if !present {
		return fmt.Errorf("expected %s %v, but the output has no %s", key, want, key)
	}
	if !goldenValuesEqual(want, got) {
		return fmt.Errorf("expected %s %v, got %v", key, want, got)
	}
	return nil
}

func goldenValuesEqual(want, got any) bool {
	switch expected := want.(type) {
	case bool:
		actual, ok := got.(bool)
		return ok && actual == expected
	case string:
		return stringifyCEL(got) == expected
	case float64:
		return math.Abs(toFloat64(got)-expected) < goldenTolerance
	default:
		return fmt.Sprint(got) == fmt.Sprint(want)
	}
}
