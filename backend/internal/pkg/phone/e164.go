package phone

import (
	"strings"
	"unicode"
)

// plan is how one country writes its phone numbers: its calling code, the
// prefix a number carries inside the country only, and how many digits follow.
type plan struct {
	code, trunk string
	least, most int
}

// plans are the countries a company can be in (countrydefaults).
var plans = map[string]plan{
	"AE": {"971", "0", 8, 9}, "AT": {"43", "0", 7, 13}, "AU": {"61", "0", 9, 9}, "BE": {"32", "0", 8, 9},
	"BH": {"973", "", 8, 8}, "BR": {"55", "0", 10, 11}, "CA": {"1", "1", 10, 10}, "CH": {"41", "0", 9, 9},
	"CN": {"86", "0", 10, 11}, "DE": {"49", "0", 6, 13}, "DK": {"45", "", 8, 8}, "EG": {"20", "0", 8, 10},
	"ES": {"34", "", 9, 9}, "FR": {"33", "0", 9, 9}, "GB": {"44", "0", 9, 10}, "GR": {"30", "", 10, 10},
	"ID": {"62", "0", 8, 12}, "IE": {"353", "0", 7, 9}, "IN": {"91", "0", 10, 10}, "IT": {"39", "", 6, 11},
	"JO": {"962", "0", 8, 9}, "JP": {"81", "0", 9, 10}, "KE": {"254", "0", 9, 9}, "KW": {"965", "", 8, 8},
	"LB": {"961", "0", 7, 8}, "MA": {"212", "0", 9, 9}, "MX": {"52", "", 10, 10}, "MY": {"60", "0", 7, 10},
	"NG": {"234", "0", 7, 10}, "NL": {"31", "0", 9, 9}, "NO": {"47", "", 8, 8}, "NZ": {"64", "0", 8, 10},
	"OM": {"968", "", 8, 8}, "PH": {"63", "0", 8, 10}, "PK": {"92", "0", 9, 10}, "PL": {"48", "", 9, 9},
	"PT": {"351", "", 9, 9}, "QA": {"974", "", 8, 8}, "SA": {"966", "0", 8, 9}, "SE": {"46", "0", 7, 13},
	"SG": {"65", "", 8, 8}, "TN": {"216", "", 8, 8}, "TR": {"90", "0", 10, 10}, "US": {"1", "1", 10, 10},
	"ZA": {"27", "0", 9, 9},
}

// byCode is the plan of a calling code; the countries of +1 share one.
var byCode = func() map[string]plan {
	out := map[string]plan{}
	for _, p := range plans {
		out[p.code] = p
	}
	return out
}()

const (
	leastE164 = 8
	mostE164  = 15
)

// E164 is phone as the world dials it, "+201001234567", and whether it could
// be written so. A number without a country code is read as one of region, an
// ISO 3166-1 alpha-2 code: "010 0123 4567" in "EG" is the same phone. A number
// that fits no country's length is refused, so nothing malformed is ever sent.
func E164(phone, region string) (string, bool) {
	digits, international := split(phone)
	home, known := plans[strings.ToUpper(strings.TrimSpace(region))]
	switch {
	case international:
	case strings.HasPrefix(digits, "00"):
		digits = digits[2:]
	case known && home.code == "1" && strings.HasPrefix(digits, "011"):
		digits = digits[3:]
	case !known:
		return "", false
	default:
		if national, ok := home.national(digits); ok {
			return "+" + home.code + national, true
		}
		// Typed with the country code and no plus: "20 100 123 4567".
		if rest, found := strings.CutPrefix(digits, home.code); found && home.fits(rest) {
			return "+" + digits, true
		}
		return "", false
	}
	return abroad(digits)
}

// abroad checks a number that names its country.
func abroad(digits string) (string, bool) {
	if len(digits) < leastE164 || len(digits) > mostE164 || digits[0] == '0' {
		return "", false
	}
	for size := 3; size >= 1; size-- {
		p, ok := byCode[digits[:size]]
		if !ok {
			continue
		}
		rest := digits[size:]
		// People keep the 0 of the number they know: "+44 (0)20 7946 0958".
		if p.trunk == "0" {
			rest = strings.TrimPrefix(rest, "0")
		}
		if !p.fits(rest) {
			return "", false
		}
		return "+" + p.code + rest, true
	}
	return "+" + digits, true
}

func (p plan) fits(national string) bool {
	if len(national) < p.least || len(national) > p.most {
		return false
	}
	switch p.code {
	case "39":
		return true
	case "1":
		return national[0] >= '2'
	}
	return national[0] != '0'
}

// national is digits without the prefix used inside the country.
func (p plan) national(digits string) (string, bool) {
	switch {
	case p.trunk == "0":
		digits = strings.TrimPrefix(digits, "0")
	case p.trunk != "" && len(digits) > p.most:
		digits = strings.TrimPrefix(digits, p.trunk)
	}
	return digits, p.fits(digits)
}

// split returns the digits of phone, in any script, and whether it starts with
// a plus.
func split(phone string) (digits string, international bool) {
	phone = strings.TrimSpace(phone)
	var b strings.Builder
	for _, r := range phone {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case unicode.IsDigit(r):
			for _, set := range unicode.Digit.R16 {
				if r >= rune(set.Lo) && r <= rune(set.Hi) {
					b.WriteRune('0' + (r-rune(set.Lo))%10)
				}
			}
		}
	}
	return b.String(), strings.HasPrefix(phone, "+") || strings.HasPrefix(phone, "＋")
}
