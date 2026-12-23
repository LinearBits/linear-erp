package einvoice

import (
	"strings"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/LinearBits/linear-erp/internal/platform/countrydefaults"
)

// unitOne counts things that have no unit of their own (UN/ECE recommendation
// 20: "one").
const unitOne = "C62"

// unitCodes are the UN/ECE recommendation 20 codes of the units a product can
// have; packages are those of recommendation 21 behind an X.
var unitCodes = map[string]string{
	"": unitOne, "unit": unitOne, "units": unitOne, "one": unitOne,
	"pc": "H87", "pcs": "H87", "piece": "H87", "pieces": "H87",
	"ea": "EA", "each": "EA", "doz": "DZN", "dozen": "DZN", "pr": "PR", "pair": "PR", "set": "SET",
	"pk": "XPK", "pack": "XPK", "box": "XBX", "case": "XCS", "ctn": "XCT", "carton": "XCT", "plt": "XPX", "pallet": "XPX",
	"bag": "XBG", "btl": "XBO", "bottle": "XBO", "can": "XCA", "roll": "XRO",
	"kg": "KGM", "kilogram": "KGM", "g": "GRM", "gram": "GRM", "mg": "MGM", "t": "TNE", "ton": "TNE", "lb": "LBR", "oz": "ONZ",
	"l": "LTR", "liter": "LTR", "litre": "LTR", "ml": "MLT", "gal": "GLL",
	"m": "MTR", "meter": "MTR", "metre": "MTR", "cm": "CMT", "mm": "MMT", "km": "KMT", "ft": "FOT", "in": "INH",
	"m²": "MTK", "m2": "MTK", "m³": "MTQ", "m3": "MTQ",
	"hr": "HUR", "hour": "HUR", "min": "MIN", "minute": "MIN", "day": "DAY", "week": "WEE", "month": "MON", "year": "ANN",
}

func unitCode(unit string) (string, bool) {
	code, ok := unitCodes[strings.ToLower(strings.TrimSpace(unit))]
	if !ok {
		return unitOne, false
	}
	return code, true
}

// countries are the ISO 3166-1 codes by every name a country goes by here.
var countries = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for a := 'A'; a <= 'Z'; a++ {
		for b := 'A'; b <= 'Z'; b++ {
			code := string([]rune{a, b})
			region, err := language.ParseRegion(code)
			if err != nil || !region.IsCountry() || region.String() != code {
				continue
			}
			out[strings.ToLower(code)] = code
			for _, names := range []display.Namer{display.English.Regions(), display.Arabic.Regions()} {
				if name := names.Name(region); name != "" {
					out[strings.ToLower(name)] = code
				}
			}
		}
	}
	return out
})

// otherNames are ones people write that the lists above do not have.
var otherNames = map[string]string{
	"türkiye": "TR", "uk": "GB", "great britain": "GB", "usa": "US", "uae": "AE", "ksa": "SA", "palestine": "PS",
	"hong kong": "HK", "macau": "MO", "macao": "MO", "ivory coast": "CI", "côte d'ivoire": "CI", "south korea": "KR", "czech republic": "CZ",
}

func countryCode(country string) (string, bool) {
	country = strings.TrimSpace(country)
	if known, ok := countrydefaults.Lookup(country); ok {
		return known.ISO2, true
	}
	name := strings.ToLower(country)
	if code, ok := otherNames[name]; ok {
		return code, true
	}
	code, ok := countries()[name]
	return code, ok
}

// gtin is the barcode when it is a GS1 number: 8, 12, 13 or 14 digits that end
// in their check digit.
func gtin(barcode string) string {
	switch len(barcode) {
	case 8, 12, 13, 14:
	default:
		return ""
	}
	sum := 0
	for i := range len(barcode) {
		digit := int(barcode[len(barcode)-1-i]) - '0'
		if digit < 0 || digit > 9 {
			return ""
		}
		if i%2 == 1 {
			digit *= 3
		}
		sum += digit
	}
	if sum%10 != 0 {
		return ""
	}
	return barcode
}
