package types

import "testing"

func TestProvisionTenantRequestCountry(t *testing.T) {
	for _, tc := range []struct {
		country, currency string
		wantCurrency      string
		wantErr           bool
	}{
		{"egypt", "", "EGP", false},
		{"Ghana", "ghs", "GHS", false},
		{"Ghana", "", "", true},
		{"", "", "USD", false},
	} {
		r := ProvisionTenantRequest{StoreName: "Corner Shop", Host: "corner", Country: tc.country, Currency: tc.currency}
		r.Normalize()
		err := r.Validate()
		if (err != nil) != tc.wantErr {
			t.Fatalf("%q/%q: err = %v", tc.country, tc.currency, err)
		}
		if err == nil && r.Currency != tc.wantCurrency {
			t.Fatalf("%q: currency %s, want %s", tc.country, r.Currency, tc.wantCurrency)
		}
	}
}
