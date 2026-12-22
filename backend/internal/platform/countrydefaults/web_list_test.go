package countrydefaults

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The sign-up form offers exactly these countries, with these figures.
func TestWebCountryListMatches(t *testing.T) {
	src, err := os.ReadFile("../../../../web/erpPlatform/businessCountries.ts")
	if os.IsNotExist(err) {
		t.Skip("web sources are not in this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	web := string(src)
	if n := strings.Count(web, "{ name: '"); n != len(table) {
		t.Errorf("the form offers %d countries, the server knows %d", n, len(table))
	}
	for _, d := range table {
		row := fmt.Sprintf("{ name: '%s', currency: '%s', timeZone: '%s', taxRate: %v }", d.Name, d.Currency, d.Timezone, d.TaxRate)
		if !strings.Contains(web, row) {
			t.Errorf("web/erpPlatform/businessCountries.ts lacks %s", row)
		}
	}
}
