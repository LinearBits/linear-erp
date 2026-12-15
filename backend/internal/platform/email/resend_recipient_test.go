package email

import (
	"context"
	"net/http"
	"testing"
)

// Send through Resend takes one recipient, as SMTP Send does: a list or a
// malformed address never reaches the provider.
func TestResendSendRefusesAnythingButOneAddress(t *testing.T) {
	for _, to := range []string{"victim@example.test, attacker@example.test", "not-an-address", "a@example.test;b@example.test"} {
		s, seen := resendAt(t, http.StatusOK)
		if err := s.Send(context.Background(), to, "Hi", "<p>x</p>"); err == nil {
			t.Fatalf("%q: want an error", to)
		}
		if calls, _ := seen(); calls != 0 {
			t.Fatalf("%q: %d provider calls, want none", to, calls)
		}
	}
	s, seen := resendAt(t, http.StatusOK)
	if err := s.Send(context.Background(), "a@example.test", "Hi", "<p>x</p>"); err != nil {
		t.Fatal(err)
	}
	if calls, _ := seen(); calls != 1 {
		t.Fatalf("%d provider calls, want 1", calls)
	}
}
