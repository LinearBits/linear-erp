package taxsettings

import (
	"context"
	"testing"
)

type rows []map[string]any

func (r rows) List(_ context.Context, _ string, filters map[string]any, _, offset int32) ([]map[string]any, int64, error) {
	if offset > 0 {
		return nil, 0, nil
	}
	var out []map[string]any
	for _, row := range r {
		if row["category"] == filters["category"] && row["company_id"] == filters["company_id"] {
			out = append(out, row)
		}
	}
	return out, int64(len(out)), nil
}

func TestLoadDefaultsAndSavedValues(t *testing.T) {
	ctx := context.Background()
	got, err := Load(ctx, rows{}, "c1")
	if err != nil || got != Defaults() || got.PurchasePricesIncludeTax || got.FilingFrequency != FilingQuarterly || got.TaxOnDeposits {
		t.Fatalf("defaults = %+v (%v)", got, err)
	}
	saved := rows{
		{"category": "tax", "company_id": "c1", "setting_key": KeyPurchasePricesIncludeTax, "setting_value": "true"},
		{"category": "tax", "company_id": "c1", "setting_key": KeyFilingFrequency, "setting_value": "monthly"},
		{"category": "tax", "company_id": "c1", "setting_key": KeyTaxOnDeposits, "setting_value": "true"},
		{"category": "tax", "company_id": "c2", "setting_key": KeyFilingFrequency, "setting_value": "monthly"},
	}
	got, err = Load(ctx, saved, "c1")
	if err != nil || !got.PurchasePricesIncludeTax || !got.TaxOnDeposits || got.FilingFrequency != FilingMonthly {
		t.Fatalf("saved = %+v (%v)", got, err)
	}
	// A bad saved value keeps its default instead of breaking a bill.
	bad := rows{
		{"category": "tax", "company_id": "c1", "setting_key": KeyPurchasePricesIncludeTax, "setting_value": `"yes"`},
		{"category": "tax", "company_id": "c1", "setting_key": KeyFilingFrequency, "setting_value": "weekly"},
	}
	if got, _ = Load(ctx, bad, "c1"); got != Defaults() {
		t.Fatalf("bad values = %+v, want defaults", got)
	}
}

func TestValidateRow(t *testing.T) {
	for _, tc := range []struct {
		category, key string
		value         any
		ok            bool
	}{
		{"tax", KeyPurchasePricesIncludeTax, "true", true},
		{"tax", KeyPurchasePricesIncludeTax, "false", true},
		{"tax", KeyPurchasePricesIncludeTax, `"maybe"`, false},
		{"tax", KeyTaxOnDeposits, "true", true},
		{"tax", KeyTaxOnDeposits, `"maybe"`, false},
		{"tax", "return_type", `"vat_return"`, false},
		{"tax", KeyFilingFrequency, `"monthly"`, true},
		{"tax", KeyFilingFrequency, "12", false},
		{"tax", "rounding_method", `"per_line"`, false},
		{"sales", "anything", "1", true},
	} {
		if err := ValidateRow(tc.category, tc.key, tc.value); (err == nil) != tc.ok {
			t.Errorf("%s.%s=%v: err %v, want ok=%v", tc.category, tc.key, tc.value, err, tc.ok)
		}
	}
}
