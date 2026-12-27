package conv

import "testing"

func TestFirstNonBlank(t *testing.T) {
	if got := FirstNonBlank("", "  ", "\tfoo ", "bar"); got != "foo" {
		t.Fatalf("FirstNonBlank = %q, want %q", got, "foo")
	}
	if got := FirstNonBlank("", "   "); got != "" {
		t.Fatalf("FirstNonBlank all blank = %q, want empty", got)
	}
}
