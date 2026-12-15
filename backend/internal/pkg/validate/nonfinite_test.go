package validate

import "testing"

func TestNumericValidatorsRejectNonFiniteJSONStrings(t *testing.T) {
	for _, raw := range []string{"NaN", "Inf", "-Inf"} {
		for name, check := range map[string]func(map[string]any) error{
			"positive": func(data map[string]any) error {
				_, _, err := RequirePositiveFloat(data, "amount", "invalid amount")
				return err
			},
			"nonnegative": func(data map[string]any) error {
				_, _, err := RequireNonNegativeFloat(data, "amount", "invalid amount")
				return err
			},
			"optional": func(data map[string]any) error {
				_, _, err := OptionalNonNegative(data, "amount")
				return err
			},
		} {
			t.Run(name+"/"+raw, func(t *testing.T) {
				data := map[string]any{"amount": raw}
				if err := check(data); err == nil {
					t.Fatal("accepted a non-finite amount")
				}
				if data["amount"] != raw {
					t.Fatal("invalid amount was written back")
				}
			})
		}
	}
}
