package recordfields

import (
	"strings"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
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

// Inside is Phrase as it reads after other words: "sales order", "POS checkout".
func Inside(name string) string {
	first, rest, _ := strings.Cut(Phrase(name), " ")
	if !acronyms[strings.ToLower(first)] {
		first = strings.ToLower(first)
	}
	return strings.TrimSpace(first + " " + rest)
}

// Noun is Inside with its article: "a sales order", "an expense", "an RFQ".
func Noun(name string) string {
	phrase := Inside(name)
	if phrase == "" {
		return ""
	}
	first, _, _ := strings.Cut(phrase, " ")
	article := "a "
	if spokenVowel(first) {
		article = "an "
	}
	return article + phrase
}

// Spelled is a record type with a capital where each of its words starts:
// "SalesOrder". A type its module declared in lower case takes its words from
// its table (sales_orders).
func Spelled(entity string) string {
	def, ok := entityregistry.Get(entity)
	if !ok {
		return entity
	}
	if def.CanonicalName != strings.ToLower(def.CanonicalName) {
		return def.CanonicalName
	}
	table := strings.TrimSpace(def.TableName)
	for _, words := range []string{singular(table), table} {
		var spelled strings.Builder
		for _, word := range strings.Split(words, "_") {
			if word != "" {
				spelled.WriteString(strings.ToUpper(word[:1]) + word[1:])
			}
		}
		if entitypolicy.NormalizeEntity(spelled.String()) == def.Name {
			return spelled.String()
		}
	}
	return def.CanonicalName
}

func singular(table string) string {
	for _, ending := range []struct{ many, one string }{
		{"ies", "y"}, {"sses", "ss"}, {"xes", "x"}, {"ches", "ch"}, {"shes", "sh"}, {"ss", "ss"}, {"s", ""},
	} {
		if stem, ok := strings.CutSuffix(table, ending.many); ok {
			return stem + ending.one
		}
	}
	return table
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
