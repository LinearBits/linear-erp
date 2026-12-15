package phone

import "testing"

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"+1 (555) 010-3": "+15550103",
		"+15550103":      "+15550103",
		" 0555 010 3 ":   "05550103",
		"+":              "",
		"":               "",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
