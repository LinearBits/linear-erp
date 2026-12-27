package logic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// A float holds about 15 digits, and what follows them is noise of the
// calculation it comes from: 3.3/3 is 1.0999999999999999 and 0.1+0.2-0.3 is
// 5.551115123125783e-17. The engine compares digit by digit, so a price at
// exactly the minimum would be below it and a balance of nothing above zero.
const (
	floatDigits   = 15
	decimalPlaces = 10
)

// The engine keeps a number as a 96-bit integer. Handed one it cannot hold, it
// aborts the whole process rather than failing the evaluation.
var engineLargestMantissa, _ = new(big.Int).SetString("79228162514264337593543950335", 10)

// engineInput re-encodes a decision input so every number in it is one the
// engine can hold and people would write: the noise of a calculation is rounded
// off, and a number too large for the engine is refused.
func engineInput(input any) (json.RawMessage, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("decision input is not JSON: %w", err)
	}
	// Fast path: json.Marshal emits valid JSON; if every number token is at
	// most 15 bytes and has no exponent, engineNumber leaves every value
	// unchanged so we avoid decoding and re-marshaling the whole object tree.
	if !needsNumberSanitization(raw) {
		return json.RawMessage(raw), nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("decision input is not JSON: %w", err)
	}
	value, err = engineNumbers(value, "input")
	if err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

// needsNumberSanitization scans valid JSON bytes without allocating and
// returns true if any JSON number token exceeds 15 characters or uses
// scientific notation (e/E). String literals are skipped verbatim.
func needsNumberSanitization(raw []byte) bool {
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '"' {
			i++
			for i < len(raw) {
				if raw[i] == '\\' {
					i += 2
					continue
				}
				if raw[i] == '"' {
					break
				}
				i++
			}
			continue
		}
		if c == '-' || (c >= '0' && c <= '9') {
			start := i
			for i < len(raw) {
				ch := raw[i]
				if ch == 'e' || ch == 'E' {
					return true
				}
				if (ch >= '0' && ch <= '9') || ch == '.' || ch == '-' || ch == '+' {
					i++
					continue
				}
				break
			}
			if i-start > 15 {
				return true
			}
			i-- // outer loop increments i
		}
	}
	return false
}

func engineNumbers(value any, path string) (any, error) {
	switch typed := value.(type) {
	case json.Number:
		return engineNumber(typed, path)
	case map[string]any:
		for key, item := range typed {
			fixed, err := engineNumbers(item, path+"."+key)
			if err != nil {
				return nil, err
			}
			typed[key] = fixed
		}
	case []any:
		for i, item := range typed {
			fixed, err := engineNumbers(item, path+"["+strconv.Itoa(i)+"]")
			if err != nil {
				return nil, err
			}
			typed[i] = fixed
		}
	}
	return value, nil
}

func engineNumber(number json.Number, path string) (json.Number, error) {
	text := number.String()
	// Short and written without an exponent: at most 15 digits, which always fit.
	if len(text) <= 15 && !strings.ContainsAny(text, "eE") {
		return number, nil
	}
	tooLarge := fmt.Errorf("%s holds %s, a number too large for a decision table", path, text)
	negative := strings.HasPrefix(text, "-")
	mantissa, exponentText, _ := strings.Cut(strings.ToLower(strings.TrimPrefix(text, "-")), "e")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	// The number is digits × 10^-scale.
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return "0", nil
	}
	scale := len(fraction)
	if exponentText != "" {
		exponent, err := strconv.Atoi(exponentText)
		if err != nil || exponent > 1000 || exponent < -1000 {
			if strings.HasPrefix(exponentText, "-") {
				return "0", nil
			}
			return "", tooLarge
		}
		scale -= exponent
	}
	if scale < 0 {
		if len(digits)-scale > len(engineLargestMantissa.String()) {
			return "", tooLarge
		}
		digits, scale = digits+strings.Repeat("0", -scale), 0
	}
	if places := min(max(floatDigits-(len(digits)-scale), 0), decimalPlaces); scale > places {
		digits, scale = roundOff(digits, scale-places), places
	}
	if strings.Trim(digits, "0") == "" {
		return "0", nil
	}
	for scale > 0 && strings.HasSuffix(digits, "0") {
		digits, scale = digits[:len(digits)-1], scale-1
	}
	if value, _ := new(big.Int).SetString(digits, 10); value.Cmp(engineLargestMantissa) > 0 {
		return "", tooLarge
	}
	if len(digits) <= scale {
		digits = strings.Repeat("0", scale-len(digits)+1) + digits
	}
	plain := digits
	if scale > 0 {
		plain = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if negative {
		plain = "-" + plain
	}
	return json.Number(plain), nil
}

// roundOff drops the last `drop` digits, rounding half away from zero.
func roundOff(digits string, drop int) string {
	if drop > len(digits) {
		return "0"
	}
	kept := new(big.Int)
	if drop < len(digits) {
		kept.SetString(digits[:len(digits)-drop], 10)
	}
	if digits[len(digits)-drop] >= '5' {
		kept.Add(kept, big.NewInt(1))
	}
	return kept.String()
}
