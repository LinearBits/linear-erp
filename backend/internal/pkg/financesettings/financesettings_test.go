package financesettings

import (
	"reflect"
	"testing"
)

func TestDefaultsWhenUnsetOrGarbage(t *testing.T) {
	for _, s := range []map[string]any{
		{},
		{KeyDocumentCurrencies: "USD", KeyAgingBuckets: []any{90.0, 30.0}, KeyDefaultBillTerms: "net_45"},
		Settings(`not json`),
	} {
		if got := DocumentCurrencies(s); !reflect.DeepEqual(got, DefaultDocumentCurrencies) {
			t.Errorf("currencies = %v", got)
		}
		if got := AgingBuckets(s); !reflect.DeepEqual(got, DefaultAgingBuckets) {
			t.Errorf("buckets = %v", got)
		}
		if got := BillTerms(s); got != DefaultBillTerms {
			t.Errorf("bill terms = %q", got)
		}
	}
}

func TestSavedValuesAreRead(t *testing.T) {
	s := Settings(`{"document_currencies":["usd"],"aging_buckets":[15,45],"default_bill_terms":"net_60"}`)
	if got := DocumentCurrencies(s); !reflect.DeepEqual(got, []string{"USD"}) {
		t.Errorf("currencies = %v", got)
	}
	if !CurrencyAllowed(s, "KWD", "kwd") || !CurrencyAllowed(s, "KWD", "USD") || CurrencyAllowed(s, "KWD", "EUR") {
		t.Error("allowed: base and USD only")
	}
	if got := AgingBuckets(s); !reflect.DeepEqual(got, []int{15, 45}) {
		t.Errorf("buckets = %v", got)
	}
	if got := BillTerms(s); got != "net_60" {
		t.Errorf("bill terms = %q", got)
	}
	// An empty list allows the base currency only.
	none := map[string]any{KeyDocumentCurrencies: []any{}}
	if CurrencyAllowed(none, "EGP", "USD") || !CurrencyAllowed(none, "EGP", "EGP") {
		t.Error("empty list: base only")
	}
}

func TestAgingLabelsAndIndex(t *testing.T) {
	if got := AgingLabels([]int{30, 60, 90}); !reflect.DeepEqual(got, []string{"current", "1-30", "31-60", "61-90", "90+"}) {
		t.Errorf("labels = %v", got)
	}
	limits := []int{15, 45}
	for days, want := range map[int]int{-3: 0, 0: 0, 1: 1, 15: 1, 16: 2, 45: 2, 46: 3, 400: 3} {
		if got := AgingBucketIndex(limits, days); got != want {
			t.Errorf("index(%d) = %d, want %d", days, got, want)
		}
	}
}

func TestValidate(t *testing.T) {
	ok := map[string]any{KeyDocumentCurrencies: []any{"usd", "USD", " eur "}, KeyAgingBuckets: []any{30.0, 60.0}, KeyDefaultBillTerms: "immediate"}
	if err := Validate(ok); err != nil {
		t.Fatal(err)
	}
	if got := ok[KeyDocumentCurrencies]; !reflect.DeepEqual(got, []string{"USD", "EUR"}) {
		t.Errorf("normalized currencies = %v", got)
	}
	for name, bad := range map[string]map[string]any{
		"currency code":  {KeyDocumentCurrencies: []any{"US"}},
		"currency type":  {KeyDocumentCurrencies: "USD"},
		"buckets order":  {KeyAgingBuckets: []any{60.0, 30.0}},
		"buckets equal":  {KeyAgingBuckets: []any{30.0, 30.0}},
		"buckets frac":   {KeyAgingBuckets: []any{30.5}},
		"buckets zero":   {KeyAgingBuckets: []any{0.0}},
		"buckets empty":  {KeyAgingBuckets: []any{}},
		"buckets many":   {KeyAgingBuckets: []any{1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0}},
		"terms unknown":  {KeyDefaultBillTerms: "net_45"},
		"terms not text": {KeyDefaultBillTerms: 30.0},
	} {
		if err := Validate(bad); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestExpenseCategoryAccounts(t *testing.T) {
	s := map[string]any{KeyExpenseCategoryAccounts: map[string]any{"Rent": " acc-1 ", "Transport": ""}}
	if err := Validate(s); err != nil {
		t.Fatal(err)
	}
	if got := ExpenseCategoryAccount(s, "rent"); got != "acc-1" {
		t.Errorf("rent = %q", got)
	}
	if got := ExpenseCategoryAccount(s, "transport"); got != "" {
		t.Errorf("transport = %q, want automatic", got)
	}
	for _, bad := range []any{"acc-1", map[string]any{"travel": "acc-1"}, map[string]any{"rent": 5.0}} {
		if err := Validate(map[string]any{KeyExpenseCategoryAccounts: bad}); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}
