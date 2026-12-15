package logging

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A value was cut at a byte count. Arabic takes two bytes a letter, so every
// second cut landed inside a character and the logged (and audited) value
// ended in half of one.
func TestTruncateAtKeepsWholeCharacters(t *testing.T) {
	arabic := strings.Repeat("م", 40) // 80 bytes
	for _, max := range []int{10, 11, 79} {
		got := truncateAt(arabic, max)
		if !utf8.ValidString(got) {
			t.Fatalf("truncateAt(_, %d) = %q: not valid UTF-8", max, got)
		}
		if !strings.HasSuffix(got, "...[truncated]") || len(got) > max+len("...[truncated]") {
			t.Fatalf("truncateAt(_, %d) = %q", max, got)
		}
	}
	if got := truncateAt("short", 10); got != "short" {
		t.Fatalf("a value within the limit changed: %q", got)
	}
	if got := truncateAt("abcdefghij-more", 10); got != "abcdefghij...[truncated]" {
		t.Fatalf("ASCII cut = %q", got)
	}
}
