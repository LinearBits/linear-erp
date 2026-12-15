package reportsettings

import "testing"

func TestValidateRow(t *testing.T) {
	for key, raw := range map[string]any{
		KeyDefaultPeriod:  `"last_quarter"`,
		KeyAutoRefresh:    "true",
		KeyRefreshMinutes: "15",
		KeyExportFormat:   `"xlsx"`,
	} {
		if err := ValidateRow(Category, key, raw); err != nil {
			t.Errorf("%s=%v: %v", key, raw, err)
		}
	}
	for key, raw := range map[string]any{
		KeyDefaultPeriod:  `"forever"`,
		KeyAutoRefresh:    `"yes"`,
		KeyRefreshMinutes: "0",
		KeyExportFormat:   `"pdf"`,
		"dashboard_theme": `"dark"`,
	} {
		if err := ValidateRow(Category, key, raw); err == nil {
			t.Errorf("%s=%v accepted", key, raw)
		}
	}
	if err := ValidateRow("sales", KeyExportFormat, `"pdf"`); err != nil {
		t.Fatalf("another category must pass: %v", err)
	}
}
