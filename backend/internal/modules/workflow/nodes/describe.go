package nodes

import (
	"encoding/json"
	"reflect"
	"strconv"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
)

// A node error is written to the server log and stored in run history exactly
// as the node worded it, so it may repeat only a little of what the node was
// given: a megabyte of text or a customer record belongs in neither place.
// Every message that names a rejected value goes through the helpers below.

// MaxExcerptLength is the most characters of an input an error message
// repeats.
const MaxExcerptLength = 60

// excerptLead is how many of those characters ExcerptAround keeps in front of
// the position it is asked about: what led up to a mistake explains more than
// what follows it.
const excerptLead = MaxExcerptLength * 2 / 3

// Excerpt returns text short enough to repeat in an error message: up to
// MaxExcerptLength characters as they are, longer text cut there and marked
// with "…".
func Excerpt(text string) string {
	return ExcerptAround(text, 0)
}

// ExcerptAround is Excerpt for text in which one place matters, such as the
// position where a path stops making sense: it keeps the MaxExcerptLength
// characters around byte offset and marks every side it cut with "…".
func ExcerptAround(text string, offset int) string {
	if len(text) <= MaxExcerptLength {
		return text
	}
	offset = min(max(offset, 0), len(text))
	start := stepBack(text, offset, excerptLead)
	end, taken := stepForward(text, start, MaxExcerptLength)
	// Near the end of the text the window is filled from the front instead.
	start = stepBack(text, start, MaxExcerptLength-taken)

	window := text[start:end]
	if start > 0 {
		window = "…" + window
	}
	if end < len(text) {
		window += "…"
	}
	return window
}

// stepBack returns the byte position up to count characters in front of pos.
func stepBack(text string, pos, count int) int {
	for ; count > 0 && pos > 0; count-- {
		_, size := utf8.DecodeLastRuneInString(text[:pos])
		pos -= size
	}
	return pos
}

// stepForward returns the byte position up to count characters behind pos and
// how many characters that was.
func stepForward(text string, pos, count int) (end, taken int) {
	for ; taken < count && pos < len(text); taken++ {
		_, size := utf8.DecodeRuneInString(text[pos:])
		pos += size
	}
	return pos, taken
}

// Describe says what a rejected input held, for an error message: `the text
// "abc"`, "the number 1.5", or the JSON type alone ("boolean", "null",
// "object", "array"). Text is cut by Excerpt and written with its control
// characters escaped; an object or an array is named and never written out.
func Describe(v any) string {
	if text, ok := textValue(v); ok {
		short := Excerpt(text)
		if short == text {
			return "the text " + strconv.Quote(text)
		}
		return "the text " + strconv.Quote(short) + " (" + strconv.Itoa(utf8.RuneCountInString(text)) + " characters)"
	}
	if n, ok := ToNumber(v); ok {
		return "the number " + FormatNumber(n)
	}
	if reflect.ValueOf(v).CanFloat() {
		return "a number that is not finite"
	}
	return TypeName(v)
}

// DescribeNamed is Describe for a value an author keeps under a name of their
// own choosing, such as a calculator variable or a template placeholder. Run
// history masks whatever sits under a credential-like name (apiKey, password,
// token: redact.IsSecretKey), so an error does not repeat it either: such a
// value is described by its type alone.
func DescribeNamed(name string, v any) string {
	if !redact.IsSecretKey(name) {
		return Describe(v)
	}
	if _, isText := textValue(v); isText {
		return "text"
	}
	return TypeName(v)
}

// textValue returns the text a value of a string type holds. A json.Number is
// a number although Go stores it as a string.
func textValue(v any) (string, bool) {
	if _, isNumber := v.(json.Number); isNumber {
		return "", false
	}
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.String {
		return rv.String(), true
	}
	return "", false
}
