package http

import "testing"

func TestSanitizeContentDispositionFilename_stripsQuotesAndBackslashes(t *testing.T) {
	t.Parallel()
	got := SanitizeContentDispositionFilename("evil\"name\\trail")
	if got != "evilnametrail" {
		t.Fatalf("got %q", got)
	}
}

func TestSafeFilenameForPath_rejectsTraversal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
	}{
		{"../etc/passwd", ""},
		{"subdir/file", ""},
		{"ok.pdf", "ok.pdf"},
	}
	for _, tt := range tests {
		if got := SafeFilenameForPath(tt.in); got != tt.want {
			t.Fatalf("SafeFilenameForPath(%q) = %q want %q", tt.in, got, tt.want)
		}
	}
}
