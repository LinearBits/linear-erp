package logging

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"sort"
	"strings"
	"time"
)

func sanitizeAttr(attr slog.Attr) slog.Attr {
	return sanitizeAttrInternal(attr, true)
}

func sanitizeAttrNoTrim(attr slog.Attr) slog.Attr {
	return sanitizeAttrInternal(attr, false)
}

func sanitizeAttrInternal(attr slog.Attr, truncate bool) slog.Attr {
	attr.Value = attr.Value.Resolve()
	if shouldDropAttr(strings.ToLower(attr.Key)) {
		// Empty key tells slog to omit this attribute from output.
		return slog.Attr{}
	}
	if shouldRedact(attr.Key) {
		return slog.String(attr.Key, "[redacted]")
	}
	if attr.Value.Kind() == slog.KindGroup {
		attrs := attr.Value.Group()
		clean := make([]slog.Attr, len(attrs))
		for i, nested := range attrs {
			clean[i] = sanitizeAttrInternal(nested, truncate)
		}
		attr.Value = slog.GroupValue(clean...)
		return attr
	}
	switch v := attr.Value.Any().(type) {
	case string:
		return slog.String(attr.Key, sanitizeStringValue(v, truncate))
	case map[string]any:
		return slog.Any(attr.Key, sanitizeMap(v, 0, truncate))
	case []any:
		return slog.Any(attr.Key, sanitizeSlice(v, 0, truncate))
	case error:
		return slog.String(attr.Key, sanitizeStringValue(v.Error(), truncate))
	case nil, time.Time, time.Duration:
		return attr
	}
	// Any other map, slice or struct (a []map[string]any, a map[string]string,
	// a request struct) is walked like the kinds above.
	if clean, walked := sanitizeComposite(attr.Value.Any(), 0, truncate); walked {
		return slog.Any(attr.Key, clean)
	}
	return attr
}

// sanitizeComposite sanitizes a map, slice, array or struct of any element type
// by way of its JSON form, and reports whether v was one. Scalars, byte slices
// and values JSON cannot express are left to the caller.
func sanitizeComposite(v any, depth int, truncate bool) (any, bool) {
	rv := reflect.ValueOf(v)
	for rv.IsValid() && rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, false
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil, false
	}
	switch rv.Kind() {
	case reflect.Map, reflect.Struct, reflect.Array:
	case reflect.Slice:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			if raw, ok := v.(json.RawMessage); !ok || len(raw) == 0 {
				return nil, false
			}
		}
	default:
		return nil, false
	}
	if _, isTime := rv.Interface().(time.Time); isTime {
		return nil, false
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	var generic any
	if err := json.Unmarshal(encoded, &generic); err != nil {
		return nil, false
	}
	switch generic.(type) {
	case map[string]any, []any:
		return sanitizeValue(generic, depth, truncate), true
	}
	return nil, false
}

func shouldDropAttr(key string) bool {
	return false
}

func sanitizeMap(in map[string]any, depth int, truncate bool) map[string]any {
	return sanitizeMapInternal(in, depth, truncate)
}

func sanitizeMapInternal(in map[string]any, depth int, truncate bool) map[string]any {
	if depth > 4 {
		return map[string]any{"_truncated": "max_depth"}
	}
	out := make(map[string]any, len(in))
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if shouldRedact(k) {
			out[k] = "[redacted]"
			continue
		}
		// The value of an id, number or code field is that id: its digits are
		// not a phone number (a barcode, an employee number, "PO-0001234").
		if text, isText := in[k].(string); isText && isIdentifierKey(k) {
			out[k] = sanitizeIdentifierValue(text, truncate)
			continue
		}
		out[k] = sanitizeValue(in[k], depth+1, truncate)
	}
	return out
}

// identifierKeyWords end the name of a field that holds an id, a document
// number or a product code.
var identifierKeyWords = map[string]bool{
	"id": true, "ids": true, "number": true, "no": true, "code": true, "sku": true, "barcode": true,
	"gtin": true, "ean": true, "upc": true, "reference": true, "ref": true, "serial": true, "key": true,
}

// isIdentifierKey reports a field whose value is an identifier (id, order_id,
// invoice_number, sku, barcode, employee_no, dedup_key).
func isIdentifierKey(key string) bool {
	words := keyWords(key)
	return len(words) > 0 && identifierKeyWords[words[len(words)-1]]
}

// sanitizeIdentifierValue masks emails and secrets in an identifier value but
// leaves its digits alone.
func sanitizeIdentifierValue(value string, truncate bool) string {
	redacted := maskSensitiveText(value, false)
	if truncate {
		return truncateLogString(redacted)
	}
	return redacted
}

func RedactMap(in map[string]any) map[string]any {
	return sanitizeMap(in, 0, true)
}

func sanitizeSlice(in []any, depth int, truncate bool) []any {
	return sanitizeSliceInternal(in, depth, truncate)
}

func sanitizeSliceInternal(in []any, depth int, truncate bool) []any {
	if depth > 4 {
		return []any{"[truncated]"}
	}
	lim := len(in)
	if truncate && lim > 64 {
		lim = 64
	}
	out := make([]any, 0, lim)
	for i := 0; i < lim; i++ {
		out = append(out, sanitizeValue(in[i], depth+1, truncate))
	}
	if truncate && len(in) > lim {
		out = append(out, fmt.Sprintf("[+%d more]", len(in)-lim))
	}
	return out
}

func sanitizeValue(v any, depth int, truncate bool) any {
	if v == nil {
		return nil
	}
	if depth > 4 {
		return "[truncated]"
	}
	switch tv := v.(type) {
	case string:
		return sanitizeStringValue(tv, truncate)
	case map[string]any:
		return sanitizeMap(tv, depth, truncate)
	case []any:
		return sanitizeSlice(tv, depth, truncate)
	case time.Time:
		return tv.UTC().Format(time.RFC3339Nano)
	default:
		rt := reflect.TypeOf(v)
		if rt != nil && rt.Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil() {
			return nil
		}
		if clean, walked := sanitizeComposite(v, depth, truncate); walked {
			return clean
		}
		return v
	}
}

func sanitizeStringValue(value string, truncate bool) string {
	trimmed := strings.TrimSpace(value)
	if looksLikeJSONObject(trimmed) {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			redacted := sanitizeMapInternal(parsed, 0, truncate)
			if encoded, err := json.Marshal(redacted); err == nil {
				if truncate {
					return truncateLogString(string(encoded))
				}
				return string(encoded)
			}
		}
	}
	redacted := maskSensitiveValues(value)
	if truncate {
		return truncateLogString(redacted)
	}
	return redacted
}

// sensitiveKeyTokens contains substrings that trigger redaction when found in
// a log attribute key. Extend this list — never shrink it.
// Add the corresponding token to RedactString's inline slice below as well.
var sensitiveKeyTokens = []string{
	"password", "passwd", "pwd", "passcode", "passphrase",
	"token", "secret", "authorization",
	"cookie",
	"api_key", "apikey",
	"access_key", "refresh_token",
	"client_secret", "mfa_token", "recovery_code",
	"credit_card", "card_number", "cvv", "cvc",
	"national_id", "fiscal_number", "tax_id",
	"phone", "phone_number", "mobile",
	"email",
	"customer_name", "full_name", "first_name", "last_name",
	"address", "street",
	"dob", "birth",
	"passport", "license",
	"iban", "swift", "routing", "account_number",
	"private_key", "signing_key",
}

// sensitiveKeyWords are short tokens matched as a whole word of the key
// (pin, pos_pin, employeePin, pin_code, otp, ssn, sin) and not as a substring:
// "pin" is inside shipping_city, "sin" and "ssn" inside business_name, "otp"
// inside hotpink, and redacting those blanked ordinary fields in the audit trail.
var sensitiveKeyWords = map[string]bool{
	"pin": true, "pincode": true, "pinhash": true, "pospin": true, "pospinhash": true,
	"sin": true, "ssn": true, "otp": true,
}

// keyWords splits a key into lower-case words at separators and camelCase
// boundaries: "employeePin" and "employee-pin" are both [employee pin],
// "cardNumber" is [card number], "userID" is [user id].
func keyWords(key string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(strings.TrimSpace(key))
	isUpper := func(r rune) bool { return r >= 'A' && r <= 'Z' }
	isLower := func(r rune) bool { return r >= 'a' && r <= 'z' }
	isDigit := func(r rune) bool { return r >= '0' && r <= '9' }
	for i, r := range runes {
		switch {
		case !isUpper(r) && !isLower(r) && !isDigit(r):
			flush()
			continue
		case isUpper(r) && len(cur) > 0:
			prev := cur[len(cur)-1]
			nextLower := i+1 < len(runes) && isLower(runes[i+1])
			if isLower(prev) || isDigit(prev) || (isUpper(prev) && nextLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

// shouldRedact reports whether key names a secret or personal value. The key
// is read as written ("cardNumber", "x-api-key", "PIN") and as snake_case
// ("card_number", "x_api_key", "pin"), so the spelling does not decide.
func shouldRedact(key string) bool {
	lower := strings.ToLower(key)
	words := keyWords(key)
	snake := strings.Join(words, "_")
	for _, token := range sensitiveKeyTokens {
		if strings.Contains(lower, token) || strings.Contains(snake, token) {
			return true
		}
	}
	for _, word := range words {
		if sensitiveKeyWords[word] {
			return true
		}
	}
	// A key written all in lower case keeps no word boundaries; its lower-case
	// separators still do (pos_pin).
	for _, word := range strings.FieldsFunc(lower, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		if sensitiveKeyWords[word] {
			return true
		}
	}
	return false
}

func IsSensitiveKey(key string) bool {
	return shouldRedact(strings.TrimSpace(key))
}
