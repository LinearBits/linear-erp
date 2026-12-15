package service

import "testing"

// A tax setting is checked on save like a sales one: an unknown key or an
// unusable value is refused, a good one passes.
func TestValidateModuleSettingValue_Tax(t *testing.T) {
	if err := validateModuleSettingValue("tax", "filing_frequency", `"monthly"`); err != nil {
		t.Fatalf("monthly refused: %v", err)
	}
	if err := validateModuleSettingValue("tax", "purchase_prices_include_tax", "true"); err != nil {
		t.Fatalf("true refused: %v", err)
	}
	for key, value := range map[string]string{
		"filing_frequency":            `"weekly"`,
		"purchase_prices_include_tax": `"often"`,
		"rounding_method":             `"per_line"`,
	} {
		if err := validateModuleSettingValue("tax", key, value); err == nil {
			t.Errorf("tax.%s=%s accepted", key, value)
		}
	}
}
