package einvoice

import (
	"strings"
	"testing"
)

func TestCheckNamesWhatIsMissing(t *testing.T) {
	if found := sampleInvoice().Check(); len(found) != 1 || found[0].Blocks || found[0].At != AtProduct {
		t.Fatalf("a complete invoice only lacks one classification code, got %v", found)
	}
	for name, tc := range map[string]struct {
		change func(*Document)
		at     string
		says   string
		blocks bool
	}{
		"seller's tax number":    {func(d *Document) { d.Seller.TaxID = "" }, AtCompany, "tax number is missing, and this document charges tax", true},
		"seller's city":          {func(d *Document) { d.Seller.City = "" }, AtCompany, "street address and city", true},
		"seller's country":       {func(d *Document) { d.Seller.Country = " " }, AtCompany, "Your company has no country", true},
		"buyer":                  {func(d *Document) { d.Buyer = Party{} }, AtInvoice, "names no customer", true},
		"buyer's country":        {func(d *Document) { d.Buyer.Country = "" }, AtCustomer, "The customer has no country", true},
		"a country nobody knows": {func(d *Document) { d.Buyer.Country = "Freedonia" }, AtCustomer, `"Freedonia"`, true},
		"buyer's street":         {func(d *Document) { d.Buyer.Street = "" }, AtCustomer, "street address or city", false},
		"buyer's tax number":     {func(d *Document) { d.Buyer.TaxID = "" }, AtCustomer, "tax number is missing", false},
		"number":                 {func(d *Document) { d.Number = "" }, AtInvoice, "no number", true},
		"lines":                  {func(d *Document) { d.Lines = nil }, AtInvoice, "no lines", true},
		"credited invoice":       {func(d *Document) { d.Credit = true }, AtInvoice, "does not name the invoice", false},
		"what was sold":          {func(d *Document) { d.Lines[1].Name = "" }, AtInvoice, "Line 2 does not say what was sold", true},
		"rate of a tax":          {func(d *Document) { d.Lines[0].Taxes = nil }, AtInvoice, "Line 1 does not say at what rate", true},
		"total":                  {func(d *Document) { d.Total++ }, AtInvoice, "do not add up", true},
		"a rate that is wrong":   {func(d *Document) { d.Lines[0].Taxes[0].Rate = 14 }, AtInvoice, "not 14% of what it was charged on", true},
		"a unit without a code":  {func(d *Document) { d.Lines[0].Unit = "sack" }, AtProduct, `"sack"`, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := sampleInvoice()
			tc.change(d)
			found := d.Check()
			for _, p := range found {
				if p.At == tc.at && p.Blocks == tc.blocks && strings.Contains(p.Message, tc.says) {
					if err := Refusal(found); (err != nil) != tc.blocks {
						t.Fatalf("Refusal: %v", err)
					}
					return
				}
			}
			t.Fatalf("not said in %v", found)
		})
	}
}

func TestCountryCode(t *testing.T) {
	for country, want := range map[string]string{
		"Egypt": "EG", "eg": "EG", "مصر": "EG", "Kenya": "KE", "KE": "KE", "United States": "US", "germany": "DE", "Pakistan": "PK", "Vietnam": "VN",
		"UK": "GB", "Hong Kong": "HK",
	} {
		if got, ok := countryCode(country); !ok || got != want {
			t.Errorf("countryCode(%q) = %q %v, want %q", country, got, ok, want)
		}
	}
	// The names the address forms suggest.
	for _, country := range []string{
		"United States", "Egypt", "Saudi Arabia", "United Arab Emirates", "United Kingdom", "Canada", "Germany", "France", "Kuwait", "Qatar",
		"Bahrain", "Oman", "Jordan", "Morocco", "Türkiye", "India", "Singapore", "Australia", "Japan",
	} {
		if _, ok := countryCode(country); !ok {
			t.Errorf("countryCode(%q) is not known", country)
		}
	}
	for _, country := range []string{"", "ZZ", "EU", "Atlantis"} {
		if got, ok := countryCode(country); ok {
			t.Errorf("countryCode(%q) = %q", country, got)
		}
	}
}

func TestGTIN(t *testing.T) {
	for barcode, want := range map[string]string{
		"4006381333931": "4006381333931", "4006381333932": "", "96385074": "96385074", "036000291452": "036000291452", "ABC6381333931": "", "": "", "123": "",
	} {
		if got := gtin(barcode); got != want {
			t.Errorf("gtin(%q) = %q, want %q", barcode, got, want)
		}
	}
}
