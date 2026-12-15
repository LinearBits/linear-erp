package service

import "testing"

func TestSafeWebhookURL(t *testing.T) {
	t.Parallel()
	if got := safeWebhookURL("https://example.com/hooks/notify?token=secret"); got != "https://example.com/hooks/notify" {
		t.Fatalf("got %q", got)
	}
	if got := safeWebhookURL("not-a-url"); got != "[invalid-url]" {
		t.Fatalf("got %q", got)
	}
}
