package countrydefaults

import (
	"testing"
	"time"
)

func TestLookupEgypt(t *testing.T) {
	for _, in := range []string{"EG", "eg", " Egypt ", "مصر"} {
		d, ok := Lookup(in)
		if !ok || d.Currency != "EGP" || d.Timezone != "Africa/Cairo" || d.TaxRate != 14 || !d.PricesIncludeTax {
			t.Fatalf("Lookup(%q) = %+v, %v", in, d, ok)
		}
	}
	if _, ok := Lookup("Atlantis"); ok {
		t.Fatal("unknown country must not match")
	}
	if _, ok := Lookup(""); ok {
		t.Fatal("blank country must not match")
	}
}

func TestTableIsValid(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range table {
		if seen[d.ISO2] {
			t.Fatalf("duplicate %s", d.ISO2)
		}
		seen[d.ISO2] = true
		if _, err := time.LoadLocation(d.Timezone); err != nil {
			t.Fatalf("%s: %v", d.ISO2, err)
		}
		if len(d.Currency) != 3 || d.TaxRate < 0 || d.TaxRate >= 100 {
			t.Fatalf("%s: bad row %+v", d.ISO2, d)
		}
		if d.TaxRate > 0 && d.TaxName == "" {
			t.Fatalf("%s: a taxed country needs a tax name", d.ISO2)
		}
	}
}
