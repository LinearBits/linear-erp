package logging

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

const defaultLogMaxAttrLength = 4096

var (
	logMaxAttrLength     = defaultLogMaxAttrLength
	logMaxAttrLengthOnce sync.Once

	emailPattern = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)

	// sensitiveValuePattern matches key=value / key: value fragments for known
	// secret keys, also JSON-quoted ones ("password":"x") inside text or a
	// truncated JSON document.
	sensitiveValuePattern = regexp.MustCompile(
		`(?i)"?(password|passwd|pwd|token|secret|authorization|cookie|api_key|apikey|access_key|refresh_token|client_secret|mfa_token|bearer|card_number|cvv|cvc|iban)"?\s*[=:]\s*("[^"]*"|\S+)`,
	)

	// shortSecretValuePattern is sensitiveValuePattern for the short names
	// that are secrets only as a whole word (pin=1234, "otp": "481516").
	shortSecretValuePattern = regexp.MustCompile(
		`(?i)(^|[^a-z0-9])"?(pin|otp|ssn|x-api-key|private_key|passcode|passphrase)"?\s*[=:]\s*("[^"]*"|\S+)`,
	)

	// authSchemePattern masks the credential after an Authorization scheme
	// ("Authorization: Basic dXNlcjpwYXNz"), which the key=value pattern alone
	// would leave behind the scheme word.
	authSchemePattern = regexp.MustCompile(`(?i)(authorization"?\s*[=:]\s*"?)(basic|bearer|digest|token)\s+[^\s"]+`)

	// bearerHeaderPattern redacts Authorization: Bearer … fragments in free-form error text.
	bearerHeaderPattern = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9\-._~+/]+=*\b`)

	// jwtPattern redacts compact JWT-shaped strings (three base64url segments).
	jwtPattern = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)

	// phonePattern redacts common phone formats while preserving short numeric diagnostics.
	phonePattern = regexp.MustCompile(`(?:(?:\+|00)\d{1,3}[\s.-]?)?(?:\(?\d{2,4}\)?[\s.-]?)?\d{3}[\s.-]?\d{4,}\b`)

	// uuidPattern finds record ids: their digit runs are not phone numbers.
	uuidPattern = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
)

func initLogMaxAttrLength() {
	logMaxAttrLengthOnce.Do(func() {
		if v := strings.TrimSpace(os.Getenv("LOG_MAX_ATTR_LENGTH")); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				logMaxAttrLength = n
			}
		}
	})
}

func maxAttrLength() int {
	initLogMaxAttrLength()
	return logMaxAttrLength
}

func truncateLogString(s string) string {
	return truncateAt(s, maxAttrLength())
}

// truncateAt cuts s to at most max bytes, marked as truncated. The cut backs up
// to the start of a character: cutting inside one (Arabic text is two bytes a
// letter) left half a character at the end of the value.
func truncateAt(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max] + "...[truncated]"
}

// looksLikeJSONObject avoids json.Unmarshal on arbitrary strings that happen to start with '{'.
func looksLikeJSONObject(s string) bool {
	if !strings.HasPrefix(s, "{") {
		return false
	}
	// Require at least one quoted key and a colon within the first 512 bytes.
	probe := s
	if len(probe) > 512 {
		probe = probe[:512]
	}
	return strings.Contains(probe, `"`) && strings.Contains(probe, ":")
}

func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 || at >= len(email)-1 {
		return "[redacted]"
	}
	local := email[:at]
	domain := email[at+1:]
	if len(local) <= 2 {
		return local[:1] + "***@" + domain
	}
	return local[:1] + strings.Repeat("*", len(local)-2) + local[len(local)-1:] + "@" + domain
}

func maskPhone(phone string) string {
	digits := 0
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	if digits < 7 {
		return phone
	}
	// Long uninterrupted digit runs are usually IDs or PAN candidates, not phone numbers.
	if digits >= 12 && !strings.ContainsAny(phone, " +-().") {
		return phone
	}
	return "[redacted]"
}

// maskPhones masks phone numbers in free text. A digit run that belongs to a
// record id (inside a UUID) or to a longer token (right after a letter, as in
// a hex id or a SKU) is left as it is: masking it turned ids in
// logs and in the audit trail into "51dc…-b3dbe[redacted]".
func maskPhones(s string) string {
	matches := phonePattern.FindAllStringIndex(s, -1)
	if len(matches) == 0 {
		return s
	}
	ids := uuidPattern.FindAllStringIndex(s, -1)
	var b strings.Builder
	last := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		keep := start > 0 && isASCIILetter(s[start-1])
		if !keep {
			keep = isDecimalNumber(s, start, end) || isCodeNumber(s, start)
		}
		for _, id := range ids {
			if start < id[1] && end > id[0] {
				keep = true
				break
			}
		}
		b.WriteString(s[last:start])
		if keep {
			b.WriteString(s[start:end])
		} else {
			b.WriteString(maskPhone(s[start:end]))
		}
		last = end
	}
	b.WriteString(s[last:])
	return b.String()
}

// isDecimalNumber reports a digit run that is part of a decimal amount or
// quantity ("1250.5000", "250000.50"): a point with digits on both sides and
// no other punctuation. Amounts in an audit diff are not phone numbers.
func isDecimalNumber(s string, start, end int) bool {
	lo, hi := start, end
	for lo > 0 && (isASCIIDigit(s[lo-1]) || s[lo-1] == '.') {
		lo--
	}
	for hi < len(s) && (isASCIIDigit(s[hi]) || s[hi] == '.') {
		hi++
	}
	token := s[lo:hi]
	if strings.Count(token, ".") != 1 || strings.HasPrefix(token, ".") || strings.HasSuffix(token, ".") {
		return false
	}
	if lo > 0 && (s[lo-1] == '+' || isASCIILetter(s[lo-1])) {
		return false
	}
	for i := 0; i < len(token); i++ {
		if !isASCIIDigit(token[i]) && token[i] != '.' {
			return false
		}
	}
	return true
}

// codeNumberLabel ends just before the digits of a labelled id or code:
// "id=12345678", "order_no: 0001234", "sku=10023456".
var codeNumberLabel = regexp.MustCompile(`(?i)(id|ids|no|number|code|sku|barcode|ref|reference|serial)"?\s*[=:#]\s*"?$`)

// isCodeNumber reports a digit run that is the number part of a document or
// product code ("PO-0001234", "INV-2026-0001234", "SO_000123") or follows an
// id label. Those are record identifiers.
func isCodeNumber(s string, start int) bool {
	if start >= 2 && (s[start-1] == '-' || s[start-1] == '_' || s[start-1] == '#' || s[start-1] == '/') {
		// Walk back over the code's earlier groups to its letters.
		i := start - 1
		for i > 0 && (isASCIIDigit(s[i-1]) || s[i-1] == '-' || s[i-1] == '_' || s[i-1] == '/') {
			i--
		}
		if i > 0 && isASCIILetter(s[i-1]) {
			return true
		}
	}
	from := start - 40
	if from < 0 {
		from = 0
	}
	return codeNumberLabel.MatchString(s[from:start])
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func maskSensitiveValues(input string) string {
	return maskSensitiveText(input, true)
}

// maskSensitiveText masks emails, credentials and (when phones is set) phone
// numbers in free text.
func maskSensitiveText(input string, phones bool) string {
	out := emailPattern.ReplaceAllStringFunc(input, maskEmail)
	out = authSchemePattern.ReplaceAllString(out, "$1$2 [redacted]")
	out = bearerHeaderPattern.ReplaceAllString(out, "Bearer [redacted]")
	out = jwtPattern.ReplaceAllString(out, "[redacted]")
	// Secrets first: "pin=12345678" is a credential, not a phone number.
	out = sensitiveValuePattern.ReplaceAllString(out, "$1=[redacted]")
	out = shortSecretValuePattern.ReplaceAllString(out, "$1$2=[redacted]")
	if phones {
		out = maskPhones(out)
	}
	return out
}

// RedactString sanitizes a free-form string for logs. Structured JSON objects are
// recursively sanitized by key; plain text keeps diagnostic context and only masks
// embedded emails and explicit secret key=value fragments.
func RedactString(input string) string {
	return sanitizeStringValue(input, true)
}
