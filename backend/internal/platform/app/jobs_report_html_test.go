package app

import (
	"strings"
	"testing"
)

func TestFormatReportHTML_EscapesInterpolatedValues(t *testing.T) {
	out := formatReportHTML(`<img src=x onerror=alert(1)>`, "2026-01-01", `"><b>`, map[string]any{"name": "A & <B>"})
	for _, bad := range []string{"<img", "<b>", "<B>"} {
		if strings.Contains(out, bad) {
			t.Fatalf("unescaped %q in email body", bad)
		}
	}
	for _, want := range []string{"&lt;img src=x onerror=alert(1)&gt;", "A &amp; &lt;B&gt;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("email body missing %q", want)
		}
	}
}
