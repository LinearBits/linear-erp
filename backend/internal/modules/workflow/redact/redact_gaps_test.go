package redact

import (
	"net/http"
	"strings"
	"testing"
)

func TestStringRedactsCredentialsInURLPaths(t *testing.T) {
	for _, tc := range []struct{ in, secret string }{
		{"POST https://api.telegram.org/bot123456:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw/sendMessage failed", "AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw"},
		{"post https://hooks.slack.com/services/T000/B000/XXXXXXXXXXXXXXXXXXXXXXXX: 404", "XXXXXXXXXXXXXXXXXXXXXXXX"},
		{"https://discord.com/api/webhooks/1234567890/abcDEF-ghiJKL_mnoPQR stopped", "abcDEF-ghiJKL_mnoPQR"},
	} {
		out := String(tc.in)
		if strings.Contains(out, tc.secret) || !Masked(out) {
			t.Fatalf("String(%q) = %q", tc.in, out)
		}
	}
	// A record id in the path of any other host is not a credential.
	if in := "GET https://api.example.com/orders/3f2b9c1e-1111-2222-3333-444455556666 failed"; String(in) != in {
		t.Fatalf("an ordinary URL path was changed: %q", String(in))
	}
}

func TestStringRedactsTheWholeAuthorizationValue(t *testing.T) {
	for _, in := range []string{
		"Authorization: Bot MTk4NjIyNDgzNDcxOTI1MjQ4.Cl2FMQ.ZnCjm1XVW7vRze4b7Cq4se7kKWs",
		`request had authorization="Digest username=x, response=6629fae49393a05397450978507c4ef1"`,
	} {
		out := String(in)
		if strings.Contains(out, "MTk4NjIy") || strings.Contains(out, "6629fae4") || !Masked(out) {
			t.Fatalf("String(%q) = %q", in, out)
		}
	}
}

func TestIsSecretKeyWholeNames(t *testing.T) {
	for _, key := range []string{"pass", "pwd", "sid", "sessionId", "session_token", "jwt"} {
		if !IsSecretKey(key) {
			t.Fatalf("%q is not treated as a secret", key)
		}
	}
	for _, key := range []string{"auth", "author", "passenger", "sidebar", "compass", "session"} {
		if IsSecretKey(key) {
			t.Fatalf("%q is treated as a secret", key)
		}
	}
}

func TestValueRedactsTypedCollections(t *testing.T) {
	header := http.Header{"Authorization": {"Bearer abcdefghijklmnop"}, "Accept": {"application/json"}}
	out := Value(map[string][]string(header)).(map[string][]string)
	if out["Authorization"][0] != Placeholder || out["Accept"][0] != "application/json" {
		t.Fatalf("header = %v", out)
	}
	strs := Value(map[string]string{"api_key": "k-123456789", "note": "token=abcdefgh1234"}).(map[string]string)
	if strs["api_key"] != Placeholder || strings.Contains(strs["note"], "abcdefgh1234") {
		t.Fatalf("map[string]string = %v", strs)
	}
	list := Value([]map[string]any{{"password": "p4ss"}}).([]map[string]any)
	if list[0]["password"] != Placeholder {
		t.Fatalf("[]map = %v", list)
	}
	texts := Value([]string{"https://x.com/a?api_key=zzz"}).([]string)
	if strings.Contains(texts[0], "zzz") {
		t.Fatalf("[]string = %v", texts)
	}
}
