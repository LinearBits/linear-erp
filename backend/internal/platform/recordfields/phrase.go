package recordfields

import (
	"strings"
	"unicode"
)

// acronyms are the words a name spells in capitals.
var acronyms = map[string]bool{
	"pos": true, "po": true, "grn": true, "rma": true, "vat": true, "rfq": true, "b2b": true, "kb": true,
	"pin": true, "mfa": true, "kpi": true, "hr": true, "sla": true, "qr": true, "id": true, "url": true, "api": true,
}

// Phrase is a name from the code as people read it, a sentence-case phrase:
// "PurchaseOrder" and "purchase_order" read "Purchase order", "approveSalesOrder"
// reads "Approve sales order". An acronym stays one word in capitals
// ("POSApproval", "pos_approval" read "POS approval").
func Phrase(name string) string {
	words := Words(name)
	for i, word := range words {
		switch lower := strings.ToLower(word); {
		case acronyms[lower]:
			words[i] = strings.ToUpper(word)
		case i == 0:
			words[i] = strings.ToUpper(lower[:1]) + lower[1:]
		default:
			words[i] = lower
		}
	}
	return strings.Join(words, " ")
}

// Noun is Phrase as it reads inside a sentence, with its article: "a sales
// order", "an expense", "an RFQ".
func Noun(name string) string {
	phrase := Phrase(name)
	if phrase == "" {
		return ""
	}
	first, rest, _ := strings.Cut(phrase, " ")
	if !acronyms[strings.ToLower(first)] {
		first = strings.ToLower(first)
	}
	article := "a"
	if spokenVowel(first) {
		article = "an"
	}
	return strings.TrimSpace(article + " " + first + " " + rest)
}

// spokenVowel reports whether a word is said with a vowel first: an acronym by
// the name of its first letter, and "user" and "unit" like "you".
func spokenVowel(word string) bool {
	if acronyms[strings.ToLower(word)] {
		return strings.ContainsRune("AEFHILMNORSX", rune(word[0]))
	}
	if strings.HasPrefix(word, "user") || strings.HasPrefix(word, "unit") {
		return false
	}
	return strings.ContainsRune("aeiou", rune(word[0]))
}

// Words takes a name apart into its words, however it is spelled.
func Words(name string) []string {
	var words []string
	for _, part := range strings.FieldsFunc(name, func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || unicode.IsSpace(r)
	}) {
		words = append(words, splitCamel(part)...)
	}
	return words
}

// splitCamel splits "POSApproval" into "POS", "Approval": a word starts at an
// upper-case letter after a lower-case one, and at the last capital of a run
// followed by a lower-case letter.
func splitCamel(s string) []string {
	runes := []rune(s)
	var out []string
	start := 0
	for i := 1; i < len(runes); i++ {
		next := rune(0)
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		starts := unicode.IsUpper(runes[i]) &&
			(unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1]) || (unicode.IsUpper(runes[i-1]) && unicode.IsLower(next)))
		if starts {
			out = append(out, string(runes[start:i]))
			start = i
		}
	}
	return append(out, string(runes[start:]))
}
