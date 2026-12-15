package nodes

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExcerpt(t *testing.T) {
	sixty := strings.Repeat("a", MaxExcerptLength)
	arabic := strings.Repeat("ق", MaxExcerptLength)
	tests := []struct{ name, text, want string }{
		{"empty", "", ""},
		{"short", "N/A", "N/A"},
		{"exactly the limit", sixty, sixty},
		{"one over the limit", sixty + "b", sixty + "…"},
		{"long", strings.Repeat("a", 1<<20), sixty + "…"},
		{"counts characters, not bytes", arabic, arabic},
		{"cuts between characters", arabic + "ق", arabic + "…"},
	}
	for _, tc := range tests {
		if got := Excerpt(tc.text); got != tc.want {
			t.Errorf("%s: Excerpt = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestExcerptAround(t *testing.T) {
	text := strings.Repeat("a", 100) + "X" + strings.Repeat("b", 100)
	tests := []struct {
		name   string
		offset int
		want   string
	}{
		{"at the start", 0, strings.Repeat("a", 60) + "…"},
		{"in the middle", 100, "…" + strings.Repeat("a", 40) + "X" + strings.Repeat("b", 19) + "…"},
		{"at the end", len(text), "…" + strings.Repeat("b", 60)},
		{"past the end", len(text) + 50, "…" + strings.Repeat("b", 60)},
		{"before the start", -5, strings.Repeat("a", 60) + "…"},
	}
	for _, tc := range tests {
		if got := ExcerptAround(text, tc.offset); got != tc.want {
			t.Errorf("%s: ExcerptAround = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := ExcerptAround("$.user.name", 7); got != "$.user.name" {
		t.Errorf("short text must stay whole, got %q", got)
	}
	// An offset inside a multi-byte character must not split it.
	wide := strings.Repeat("ق", 200)
	if got := ExcerptAround(wide, 201); !utf8.ValidString(got) || utf8.RuneCountInString(got) > MaxExcerptLength+2 {
		t.Errorf("ExcerptAround split a character or ran long: %q", got)
	}
}

func TestDescribe(t *testing.T) {
	type status string
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{"text", "abc", `the text "abc"`},
		{"empty text", "", `the text ""`},
		{"named string type", status("open"), `the text "open"`},
		{"control characters are escaped", "a\nb", `the text "a\nb"`},
		{"number", 1.5, "the number 1.5"},
		{"integer", 7, "the number 7"},
		{"JSON number", json.Number("12"), "the number 12"},
		{"not finite", math.NaN(), "a number that is not finite"},
		{"boolean", true, "boolean"},
		{"null", nil, "null"},
		{"array", []any{"secret"}, "array"},
		{"object", map[string]any{"password": "hunter2"}, "object"},
	}
	for _, tc := range tests {
		if got := Describe(tc.input); got != tc.want {
			t.Errorf("%s: Describe = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// An error is logged and stored as worded: it may quote a few characters of
// what the node was given, never all of it.
func TestDescribeIsBounded(t *testing.T) {
	huge := strings.Repeat("x", 1<<20)
	got := Describe(huge)
	want := `the text "` + strings.Repeat("x", MaxExcerptLength) + `…" (1048576 characters)`
	if got != want {
		t.Fatalf("Describe of a megabyte of text = %q, want %q", got, want)
	}
	record := map[string]any{"name": "Ada", "cards": []any{huge}}
	if got := Describe(record); got != "object" {
		t.Fatalf("Describe of an object = %q, want only its type", got)
	}
}

func TestDescribeNamedNeverQuotesCredentials(t *testing.T) {
	for _, name := range []string{"apiKey", "api_key", "password", "customer.password", "stripe-token", "Authorization"} {
		if got := DescribeNamed(name, "sk_live_fake-workflow-fixture"); got != "text" {
			t.Errorf("DescribeNamed(%q) = %q, want only the type", name, got)
		}
		if got := DescribeNamed(name, map[string]any{"k": "v"}); got != "object" {
			t.Errorf("DescribeNamed(%q, object) = %q", name, got)
		}
	}
	if got := DescribeNamed("comment", "n/a"); got != `the text "n/a"` {
		t.Errorf("an ordinary name is described like any value, got %q", got)
	}
}
