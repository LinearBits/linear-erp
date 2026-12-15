package captcha

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestTurnstileRefusesTokenForOtherHostOrAction(t *testing.T) {
	v := testVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		host, action, _ := strings.Cut(r.Form.Get("response"), "|")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "hostname": host, "action": action})
	}).WithExpectations(Expectations{
		Action:    "login",
		Hostnames: []string{"https://app.example.com", "https://*.example.com:443", "*"},
	})
	if v.Action() != "login" {
		t.Fatalf("action = %q", v.Action())
	}
	ctx := context.Background()
	cases := []struct {
		token string
		ok    bool
	}{
		{"app.example.com|login", true},
		{"acme.example.com|login", true},
		{"ACME.Example.com.|login", true},
		{"example.com|login", false},
		{"evil.com|login", false},
		{"example.com.evil.com|login", false},
		{"|login", false},
		{"acme.example.com|signup", false},
		{"acme.example.com|", true},
	}
	for _, tc := range cases {
		err := v.Verify(ctx, tc.token, "")
		if tc.ok && err != nil {
			t.Fatalf("%q rejected: %v", tc.token, err)
		}
		if !tc.ok && !apperr.IsForbidden(err) {
			t.Fatalf("%q: want forbidden, got %v", tc.token, err)
		}
	}
}

func TestTurnstileWithoutExpectationsAcceptsAnyHostAndAction(t *testing.T) {
	v := testVerifier(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"hostname":"anywhere.test","action":"x"}`))
	})
	if err := v.Verify(context.Background(), "tok", ""); err != nil {
		t.Fatalf("rejected: %v", err)
	}
}
