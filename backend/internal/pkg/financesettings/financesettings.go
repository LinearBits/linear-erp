// Package financesettings reads and validates the finance keys a company keeps
// in its settings jsonb (Settings → Finance): the currencies documents may use,
// the aging columns, and the payment terms a supplier bill gets by default.
//
// A company that never saved them gets the defaults below. Readers never fail
// on a bad stored value: they fall back to the default. Validate is the save
// check (the Company update refuses what it reports).
package financesettings

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

const (
	// KeyDocumentCurrencies lists the foreign currencies (ISO codes) that
	// invoices, bills, quotations and purchase orders may be in. The base
	// currency is always allowed.
	KeyDocumentCurrencies = "document_currencies"
	// KeyAgingBuckets are the upper day limits of the aging columns after
	// "Not yet due", e.g. [30, 60, 90] → 1-30, 31-60, 61-90, over 90.
	KeyAgingBuckets = "aging_buckets"
	// KeyDefaultBillTerms is the payment terms a supplier bill gets when
	// neither the bill nor its supplier names any.
	KeyDefaultBillTerms = "default_bill_terms"
	// KeyExpenseCategoryAccounts maps an expense category (lower-case name)
	// to the expense account its spends book to.
	KeyExpenseCategoryAccounts = "expense_category_accounts"
)

// ExpenseCategories are the categories the shop expense form offers.
var ExpenseCategories = []string{"rent", "utilities", "supplies", "wages", "marketing", "maintenance", "transport", "other"}

// DefaultDocumentCurrencies is the set the document currency picker offered
// before the setting existed.
var DefaultDocumentCurrencies = []string{"EGP", "USD", "EUR", "GBP", "SAR", "AED"}

// DefaultAgingBuckets are the aging columns before the setting existed.
var DefaultAgingBuckets = []int{30, 60, 90}

// DefaultBillTerms is what the bill form started with before the setting.
const DefaultBillTerms = "net_30"

// BillTermDays are the payment terms the settings page offers.
var BillTermDays = map[string]int{"immediate": 0, "net_15": 15, "net_30": 30, "net_60": 60}

const (
	maxDocumentCurrencies = 30
	maxAgingBuckets       = 6
	maxAgingDays          = 3650
)

// Settings decodes a company's settings column (a map, JSON text or bytes).
func Settings(raw any) map[string]any {
	if out, _ := conv.JSONObject(raw); out != nil {
		return out
	}
	return map[string]any{}
}

// DocumentCurrencies is the company's allowed foreign document currencies.
func DocumentCurrencies(settings map[string]any) []string {
	raw, ok := settings[KeyDocumentCurrencies]
	if !ok || raw == nil {
		return append([]string(nil), DefaultDocumentCurrencies...)
	}
	codes, err := parseCurrencies(raw)
	if err != nil {
		return append([]string(nil), DefaultDocumentCurrencies...)
	}
	return codes
}

// CurrencyAllowed reports whether a document may be in code for a company of
// the given base currency.
func CurrencyAllowed(settings map[string]any, base, code string) bool {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || code == strings.ToUpper(strings.TrimSpace(base)) {
		return true
	}
	for _, c := range DocumentCurrencies(settings) {
		if c == code {
			return true
		}
	}
	return false
}

// AgingBuckets is the company's ascending aging limits in days.
func AgingBuckets(settings map[string]any) []int {
	raw, ok := settings[KeyAgingBuckets]
	if !ok || raw == nil {
		return append([]int(nil), DefaultAgingBuckets...)
	}
	limits, err := parseBuckets(raw)
	if err != nil {
		return append([]int(nil), DefaultAgingBuckets...)
	}
	return limits
}

// AgingLabels are the column names for limits: "current" (not yet due),
// then "1-30", "31-60", ..., and "90+" for anything older.
func AgingLabels(limits []int) []string {
	out := make([]string, 0, len(limits)+2)
	out = append(out, "current")
	from := 1
	for _, l := range limits {
		out = append(out, fmt.Sprintf("%d-%d", from, l))
		from = l + 1
	}
	last := 0
	if len(limits) > 0 {
		last = limits[len(limits)-1]
	}
	return append(out, fmt.Sprintf("%d+", last))
}

// AgingBucketIndex is the column (index into AgingLabels) of an item that is
// daysPastDue past its due date; zero or less is not yet due.
func AgingBucketIndex(limits []int, daysPastDue int) int {
	if daysPastDue <= 0 {
		return 0
	}
	for i, l := range limits {
		if daysPastDue <= l {
			return i + 1
		}
	}
	return len(limits) + 1
}

// BillTerms is the company's default supplier bill terms.
func BillTerms(settings map[string]any) string {
	if s, ok := settings[KeyDefaultBillTerms].(string); ok {
		if _, known := BillTermDays[strings.TrimSpace(s)]; known {
			return strings.TrimSpace(s)
		}
	}
	return DefaultBillTerms
}

// ExpenseCategoryAccount is the account id the company chose for an expense
// category, or "" when it chose none (the category's automatic account).
func ExpenseCategoryAccount(settings map[string]any, category string) string {
	m, ok := settings[KeyExpenseCategoryAccounts].(map[string]any)
	if !ok {
		return ""
	}
	id, _ := m[strings.ToLower(strings.TrimSpace(category))].(string)
	return strings.TrimSpace(id)
}

// Validate checks the finance keys present in settings and normalizes them in
// place (codes upper-cased and de-duplicated, limits as whole numbers).
func Validate(settings map[string]any) error {
	if raw, ok := settings[KeyDocumentCurrencies]; ok && raw != nil {
		codes, err := parseCurrencies(raw)
		if err != nil {
			return err
		}
		settings[KeyDocumentCurrencies] = codes
	}
	if raw, ok := settings[KeyAgingBuckets]; ok && raw != nil {
		limits, err := parseBuckets(raw)
		if err != nil {
			return err
		}
		settings[KeyAgingBuckets] = limits
	}
	if raw, ok := settings[KeyExpenseCategoryAccounts]; ok && raw != nil {
		m, isMap := raw.(map[string]any)
		if !isMap {
			return fmt.Errorf("expense category accounts must map a category to an account")
		}
		out := map[string]any{}
		for k, v := range m {
			cat := strings.ToLower(strings.TrimSpace(k))
			known := false
			for _, c := range ExpenseCategories {
				known = known || c == cat
			}
			id, isText := v.(string)
			id = strings.TrimSpace(id)
			if !known || !isText || len(id) > 64 {
				return fmt.Errorf("expense category accounts: %q is not a category with an account", k)
			}
			if id != "" {
				out[cat] = id
			}
		}
		settings[KeyExpenseCategoryAccounts] = out
	}
	if raw, ok := settings[KeyDefaultBillTerms]; ok && raw != nil {
		s, isText := raw.(string)
		if _, known := BillTermDays[strings.TrimSpace(s)]; !isText || !known {
			return fmt.Errorf("default bill terms must be one of immediate, net_15, net_30, net_60")
		}
		settings[KeyDefaultBillTerms] = strings.TrimSpace(s)
	}
	return nil
}

func parseCurrencies(raw any) ([]string, error) {
	list, ok := raw.([]any)
	if !ok {
		if strs, isStrs := raw.([]string); isStrs {
			for _, s := range strs {
				list = append(list, s)
			}
		} else {
			return nil, fmt.Errorf("document currencies must be a list of currency codes")
		}
	}
	if len(list) > maxDocumentCurrencies {
		return nil, fmt.Errorf("at most %d document currencies", maxDocumentCurrencies)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, isText := v.(string)
		code := strings.ToUpper(strings.TrimSpace(s))
		if !isText || len(code) != 3 || !isLetters(code) {
			return nil, fmt.Errorf("document currencies must be three-letter currency codes")
		}
		if !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out, nil
}

func isLetters(s string) bool {
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func parseBuckets(raw any) ([]int, error) {
	var list []any
	switch v := raw.(type) {
	case []any:
		list = v
	case []int:
		for _, n := range v {
			list = append(list, float64(n))
		}
	default:
		return nil, fmt.Errorf("aging columns must be a list of day counts")
	}
	if len(list) == 0 || len(list) > maxAgingBuckets {
		return nil, fmt.Errorf("aging needs 1 to %d day limits", maxAgingBuckets)
	}
	out := make([]int, 0, len(list))
	for _, v := range list {
		var f float64
		ok := true
		switch n := v.(type) {
		case float64:
			f = n
		case int:
			f = float64(n)
		case json.Number:
			var err error
			f, err = n.Float64()
			ok = err == nil
		default:
			ok = false
		}
		n := int(f)
		if !ok || float64(n) != f || n < 1 || n > maxAgingDays {
			return nil, fmt.Errorf("aging day limits must be whole days from 1 to %d", maxAgingDays)
		}
		out = append(out, n)
	}
	if !sort.IntsAreSorted(out) {
		return nil, fmt.Errorf("aging day limits must go up")
	}
	for i := 1; i < len(out); i++ {
		if out[i] == out[i-1] {
			return nil, fmt.Errorf("aging day limits must differ")
		}
	}
	return out, nil
}
