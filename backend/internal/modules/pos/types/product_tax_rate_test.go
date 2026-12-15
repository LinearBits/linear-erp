package types

import (
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func TestPosCatalogPreservesCompanyDefaultAndExplicitZeroTax(t *testing.T) {
	for _, tc := range []struct {
		name string
		rate any
	}{
		{name: "company default", rate: nil},
		{name: "explicit zero", rate: float64(0)},
		{name: "own rate", rate: float64(14)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			product, err := conv.ToStructResult[Product](map[string]any{"id": "juice", "tax_rate": tc.rate})
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(product)
			if err != nil {
				t.Fatal(err)
			}
			var catalogRow map[string]any
			if err := json.Unmarshal(encoded, &catalogRow); err != nil {
				t.Fatal(err)
			}
			if got := catalogRow["tax_rate"]; got != tc.rate {
				t.Fatalf("catalog tax_rate = %#v, want %#v", got, tc.rate)
			}
		})
	}
}
