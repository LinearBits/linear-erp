package csvcell

import "testing"

func TestSafe(t *testing.T) {
	for in, want := range map[string]string{
		"":                    "",
		"Plain text":          "Plain text",
		"-12.5":               "-12.5",
		" -12.5":              " -12.5",
		"=1+1":                "'=1+1",
		"\t=HYPERLINK(\"x\")": "'\t=HYPERLINK(\"x\")",
		"+44 20 7946 0000":    "'+44 20 7946 0000",
		"@sum":                "'@sum",
		"-inf":                "'-inf",
	} {
		if got := Safe(in); got != want {
			t.Errorf("Safe(%q) = %q, want %q", in, got, want)
		}
	}
}
