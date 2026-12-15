package templateengine

import (
	"context"
	"strings"
	"testing"
)

func TestHandlebarsEngineEscapesAndRefusesRawOutput(t *testing.T) {
	engine := NewHandlebarsEngine(NewPartialRegistry())
	out, err := engine.Render(context.Background(), `<p>{{party.name}}</p>`, map[string]any{
		"party": map[string]any{"name": `<script>alert(1)</script>`},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<script>") {
		t.Fatalf("data rendered unescaped: %s", out)
	}
	for _, raw := range []string{`{{{party.name}}}`, `{{& party.name}}`, `{{~& party.name}}`} {
		if err := engine.Validate(raw); err == nil {
			t.Fatalf("%s accepted", raw)
		}
		if _, err := engine.Render(context.Background(), raw, nil, nil); err == nil {
			t.Fatalf("%s rendered", raw)
		}
	}
	if _, err := engine.Render(context.Background(), `{{> evil}}`, nil, map[string]string{"evil": `{{{x}}}`}); err == nil {
		t.Fatal("a partial with raw output rendered")
	}
	if err := engine.Validate(`{{#if x}}`); err == nil {
		t.Fatal("expected a syntax error")
	}
}

func TestHandlebarsEnginePartials(t *testing.T) {
	partials := NewPartialRegistry()
	partials.Register("greeting", "Hello")
	engine := NewHandlebarsEngine(partials)
	out, err := engine.Render(context.Background(), `{{> greeting}} {{> name_tag}}`, map[string]any{"name": "Ada"}, map[string]string{"name_tag": "{{name}}"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Hello") || !strings.Contains(out, "Ada") {
		t.Fatalf("Render() = %q", out)
	}
}

func TestFormatCurrencyUsesMinorUnits(t *testing.T) {
	for _, tc := range []struct {
		amount   any
		currency string
		want     string
	}{
		{1234.5, "EGP", "1,234.50 EGP"},
		{1234.5, "kwd", "1,234.500 KWD"},
		{1234.5, "JPY", "1,235 JPY"},
		{-20, "USD", "-20.00 USD"},
	} {
		if got := formatCurrency(tc.amount, tc.currency, nil); got != tc.want {
			t.Fatalf("formatCurrency(%v, %s) = %q, want %q", tc.amount, tc.currency, got, tc.want)
		}
	}
}

func TestStandardDocumentRenders(t *testing.T) {
	engine := NewHandlebarsEngine(NewPartialRegistry())
	out, err := engine.Render(context.Background(), StandardDocument, map[string]any{
		"company":  map[string]any{"name": "Noor Shop"},
		"document": map[string]any{"title": "Invoice", "number": "INV-1", "currency": "EGP", "subtotal": 100.0, "tax": 14.0, "total": 114.0, "party_label": "Bill to"},
		"party":    map[string]any{"name": "Amal"},
		"lines":    []any{map[string]any{"name": "Rice", "quantity": 2.0, "unit_price": 50.0, "tax": 14.0, "amount": 100.0}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Invoice INV-1", "Noor Shop", "Amal", "Rice", "114.00 EGP"} {
		if !strings.Contains(out, want) {
			t.Fatalf("standard document lacks %q", want)
		}
	}
}

// A partial that includes itself makes raymond recurse until the process dies
// of a stack overflow, so Render must refuse it before executing.
func TestHandlebarsEngineRefusesSelfIncludingPartials(t *testing.T) {
	engine := NewHandlebarsEngine(NewPartialRegistry())
	for name, tc := range map[string]struct {
		content  string
		partials map[string]string
	}{
		"override wrapping the built-in of its name": {
			StandardDocument, map[string]string{"company_header": `<div class="brand">{{> company_header}}</div>`},
		},
		"through another partial": {
			`{{> a}}`, map[string]string{"a": `{{#if x}}{{else}}{{> b}}{{/if}}`, "b": `{{#each xs}}{{else}}{{> a}}{{/each}}`},
		},
		"computed name inside a partial": {
			`{{> a}}`, map[string]string{"a": `{{> (lower "A")}}`},
		},
		"computed name reaching a cycle": {
			`{{> (lower "A")}}`, map[string]string{"a": `{{> a}}`},
		},
	} {
		if _, err := engine.Render(context.Background(), tc.content, map[string]any{}, tc.partials); err == nil {
			t.Fatalf("%s: rendered", name)
		}
	}

	// A partial shared by two others is no cycle, and a cycle the content
	// cannot reach does not stop the company's other documents.
	out, err := engine.Render(context.Background(), `{{> a}}{{> b}}`, map[string]any{}, map[string]string{
		"a": `[a {{> c}}]`, "b": `[b {{> c}}]`, "c": `c`, "unused": `{{> unused}}`,
	})
	if err != nil || out != "[a c][b c]" {
		t.Fatalf("Render() = %q, %v", out, err)
	}
	out, err = engine.Render(context.Background(), `{{> (lower "C")}}`, map[string]any{}, map[string]string{"c": `c`})
	if err != nil || out != "c" {
		t.Fatalf("computed partial name: Render() = %q, %v", out, err)
	}
}

func TestTruncateCutsCharactersNotBytes(t *testing.T) {
	for _, tc := range []struct {
		in   string
		max  int
		want string
	}{
		{"Basmati rice 5kg", 10, "Basmati..."},
		{"أرز بسمتي", 9, "أرز بسمتي"},
		{"أرز بسمتي خمسة كيلو", 10, "أرز بسم..."},
		{"قهوة عربية", 9, "قهوة ع..."},
		{"قهوة", 2, "قه"},
		{"rice", 0, ""},
	} {
		if got := truncateString(tc.in, tc.max, nil); got != tc.want {
			t.Fatalf("truncate(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
		}
	}
}

// A unit price keeps four decimals; printing it rounds half away from zero like
// every other amount, not through binary float multiplication (1.005*100 is
// 100.49999999999999).
func TestFormatCurrencyRoundsHalfAwayFromZero(t *testing.T) {
	for _, tc := range []struct {
		amount   float64
		currency string
		want     string
	}{
		{1.005, "USD", "1.01 USD"},
		{0.575, "EGP", "0.58 EGP"},
		{-1.015, "EGP", "-1.02 EGP"},
		{0.5005, "KWD", "0.501 KWD"},
	} {
		if got := formatCurrency(tc.amount, tc.currency, nil); got != tc.want {
			t.Fatalf("formatCurrency(%v, %s) = %q, want %q", tc.amount, tc.currency, got, tc.want)
		}
	}
}

// A company template that prints an optional field without an {{#if}} around
// it gets a blank for a missing value, not Go's "<nil>".
func TestHelpersPrintNothingForAMissingValue(t *testing.T) {
	if got := formatDate(nil, "short", nil); got != "" {
		t.Fatalf("formatDate(nil) = %q", got)
	}
	if got := formatCurrency(nil, "EGP", nil); got != "" {
		t.Fatalf("formatCurrency(nil) = %q", got)
	}
}

func TestRepeatIsBounded(t *testing.T) {
	if got := repeatString("-", 40); got != strings.Repeat("-", 40) {
		t.Fatalf("repeat 40 = %q", got)
	}
	if got := repeatString("ab", 2_000_000_000); len(got) != maxRepeatBytes {
		t.Fatalf("an unbounded repeat wrote %d bytes, want %d", len(got), maxRepeatBytes)
	}
	if repeatString("", 5) != "" || repeatString("x", -1) != "" {
		t.Fatal("empty text or a negative count repeats nothing")
	}
}
