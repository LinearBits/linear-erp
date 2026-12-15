package types

import "testing"

func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{
		"+1 (555) 010-3": "+15550103",
		"+15550103":      "+15550103",
		" 010 0555 0104": "01005550104",
		"":               "",
		"  ":             "",
		"+":              "",
		"ext.":           "",
	} {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
}
