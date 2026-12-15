// Package countrydefaults holds what a new company in a given country most
// likely uses: its currency, time zone, standard sales tax and whether shelf
// prices include that tax. Provisioning applies them only to fields the
// caller left out; every one stays editable in company settings.
package countrydefaults

import "strings"

// Defaults is what a company in one country starts with.
type Defaults struct {
	// ISO2 is the ISO 3166-1 alpha-2 code.
	ISO2 string
	// Name is the English country name the company profile stores.
	Name string
	// Currency is the ISO 4217 base currency.
	Currency string
	// Timezone is the IANA zone of the capital / main business centre.
	Timezone string
	// TaxRate is the standard rate in percent; 0 where there is no national
	// sales tax or VAT (or it is set state by state).
	TaxRate float64
	// TaxName is what the standard tax is called on receipts.
	TaxName string
	// PricesIncludeTax is whether consumer prices are displayed tax-inclusive.
	PricesIncludeTax bool
}

// The countries a company currency is offered for (frontend lib/companyCurrencies).
var table = []Defaults{
	{"EG", "Egypt", "EGP", "Africa/Cairo", 14, "VAT", true},
	{"SA", "Saudi Arabia", "SAR", "Asia/Riyadh", 15, "VAT", true},
	{"AE", "United Arab Emirates", "AED", "Asia/Dubai", 5, "VAT", true},
	{"BH", "Bahrain", "BHD", "Asia/Bahrain", 10, "VAT", true},
	{"OM", "Oman", "OMR", "Asia/Muscat", 5, "VAT", true},
	{"KW", "Kuwait", "KWD", "Asia/Kuwait", 0, "", false},
	{"QA", "Qatar", "QAR", "Asia/Qatar", 0, "", false},
	{"JO", "Jordan", "JOD", "Asia/Amman", 16, "Sales tax", true},
	{"GB", "United Kingdom", "GBP", "Europe/London", 20, "VAT", true},
	{"US", "United States", "USD", "America/New_York", 0, "", false},
	{"CA", "Canada", "CAD", "America/Toronto", 5, "GST", false},
	{"AU", "Australia", "AUD", "Australia/Sydney", 10, "GST", true},
	{"JP", "Japan", "JPY", "Asia/Tokyo", 10, "Consumption tax", true},
	{"CN", "China", "CNY", "Asia/Shanghai", 13, "VAT", true},
	{"IN", "India", "INR", "Asia/Kolkata", 18, "GST", true},
	{"AT", "Austria", "EUR", "Europe/Vienna", 20, "VAT", true},
	{"BE", "Belgium", "EUR", "Europe/Brussels", 21, "VAT", true},
	{"DE", "Germany", "EUR", "Europe/Berlin", 19, "VAT", true},
	{"ES", "Spain", "EUR", "Europe/Madrid", 21, "VAT", true},
	{"FR", "France", "EUR", "Europe/Paris", 20, "VAT", true},
	{"GR", "Greece", "EUR", "Europe/Athens", 24, "VAT", true},
	{"IE", "Ireland", "EUR", "Europe/Dublin", 23, "VAT", true},
	{"IT", "Italy", "EUR", "Europe/Rome", 22, "VAT", true},
	{"NL", "Netherlands", "EUR", "Europe/Amsterdam", 21, "VAT", true},
	{"PT", "Portugal", "EUR", "Europe/Lisbon", 23, "VAT", true},
}

var aliases = map[string]string{
	"uae":                      "AE",
	"ksa":                      "SA",
	"uk":                       "GB",
	"great britain":            "GB",
	"usa":                      "US",
	"united states of america": "US",
	"misr":                     "EG",
	"مصر":                      "EG",
	"السعودية":                 "SA",
	"الإمارات":                 "AE",
}

// Lookup finds a country by ISO 3166-1 alpha-2 code, English name or a common
// alias, ignoring case and surrounding space.
func Lookup(country string) (Defaults, bool) {
	key := strings.ToLower(strings.TrimSpace(country))
	if key == "" {
		return Defaults{}, false
	}
	if code, ok := aliases[key]; ok {
		key = strings.ToLower(code)
	}
	for _, d := range table {
		if strings.ToLower(d.ISO2) == key || strings.ToLower(d.Name) == key {
			return d, true
		}
	}
	return Defaults{}, false
}
