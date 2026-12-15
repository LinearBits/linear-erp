package resilience

import "testing"

func TestHostKey(t *testing.T) {
	if got := HostKey("https://example.com/path?q=1"); got != "https://example.com" {
		t.Fatalf("got %q", got)
	}
	if got := HostKey("not a url"); got != "not a url" {
		t.Fatalf("got %q", got)
	}
}
