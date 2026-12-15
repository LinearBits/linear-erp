package redact

import (
	"strings"
	"testing"
)

func TestValueRedactsNestedAndPairs(t *testing.T) {
	in := map[string]any{
		"X-Api-Key":     "k1",
		"privateKey":    "k2",
		"refreshTokens": "k3",
		"maxTokens":     256,
		"headers":       `{"Authorization":"Bearer abcdefghijk"}`,
		"list":          []any{[]any{map[string]any{"client_secret": "k4"}}},
		"pairs":         []any{map[string]any{"name": "Authorization", "value": "Basic k5k5k5k5k5"}, map[string]any{"name": "Accept", "value": "json"}},
		"url":           "https://u:pw@api.example.com/v1?api_key=k6&page=2",
	}
	out := Value(in).(map[string]any)
	s := strings.Join([]string{toString(out)}, "")
	for _, leaked := range []string{"k1", "k2", "k3", "abcdefghijk", "k4", "k5k5k5k5k5", "k6", ":pw@"} {
		if strings.Contains(s, leaked) {
			t.Fatalf("leaked %q in %s", leaked, s)
		}
	}
	if out["maxTokens"] != 256 {
		t.Fatalf("maxTokens changed: %v", out["maxTokens"])
	}
	if !strings.Contains(s, "page=2") || !strings.Contains(s, "json") {
		t.Fatalf("non-secret data lost: %s", s)
	}
}

func TestStringRedactsErrorText(t *testing.T) {
	cases := map[string]string{
		`Get "https://api.x.com/v1/search?q=a&apiKey=SECRET1": dial tcp: timeout`: "SECRET1",
		`upstream said: Authorization: Bearer SECRET2abcdef`:                      "SECRET2abcdef",
		`failed with token=SECRET3 and more`:                                      "SECRET3",
		`https://discord.com/api/webhooks/1/SECRET4?wait=true&token=SECRET5`:      "SECRET5",
	}
	for in, secret := range cases {
		if got := String(in); strings.Contains(got, secret) {
			t.Fatalf("String(%q) = %q still contains %q", in, got, secret)
		}
	}
	if got := String("plain error: connection refused"); got != "plain error: connection refused" {
		t.Fatalf("plain text changed: %q", got)
	}
}

// Masked recognises every form the redactor leaves behind. A URL it rewrote
// carries the placeholder percent-encoded, which a search for the literal
// placeholder missed: a retry then reused a stored signed URL as if its
// signature were real.
func TestMaskedRecognisesEveryFormTheRedactorWrites(t *testing.T) {
	redacted := map[string]string{
		"secret-named key":   toString(Value(map[string]any{"apiKey": "k1"})),
		"header pair":        toString(Value(map[string]any{"name": "Authorization", "value": "abc"})),
		"bearer credential":  String("Authorization: Bearer abcdefghijklmnop"),
		"key=value in text":  String("failed with token=SECRET3 and more"),
		"JWT":                String("got eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk"),
		"JSON inside text":   String(`{"password":"hunter2"}`),
		"URL query value":    String("https://files.example.com/report.pdf?expires=1700000000&sig=abcdef0123456789"),
		"URL userinfo":       String("https://user:hunter2hunter2@api.example.com/v1"),
		"URL inside a value": toString(Value(map[string]any{"download": "see https://cdn.example.com/f?code=1234 for the file"})),
	}
	for form, text := range redacted {
		if !Masked(text) {
			t.Errorf("%s: Masked(%q) = false", form, text)
		}
	}
	for _, plain := range []string{"", "plain text", "https://api.example.com/v1?page=2", "[redacted] in lower case"} {
		if Masked(plain) {
			t.Errorf("Masked(%q) = true", plain)
		}
	}
}

func toString(v any) string {
	var b strings.Builder
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			for k, x := range t {
				b.WriteString(k + "=")
				walk(x)
				b.WriteString(";")
			}
		case []any:
			for _, x := range t {
				walk(x)
			}
		case string:
			b.WriteString(t)
		}
	}
	walk(v)
	return b.String()
}

// A plugin setting or node input named passphrase, pin, otp or cvv was stored
// in run history, and shown to a viewer of the plugin list, in clear.
func TestIsSecretKeyCoversShortCredentialNames(t *testing.T) {
	for _, key := range []string{"passphrase", "sftp_passphrase", "PIN", "otp", "card-cvv"} {
		if !IsSecretKey(key) {
			t.Errorf("IsSecretKey(%q) = false, want a credential", key)
		}
	}
	// "pin" and "otp" are credentials only as the whole key.
	for _, key := range []string{"shipping_address", "mapping", "hotpink", "pinned", "option"} {
		if IsSecretKey(key) {
			t.Errorf("IsSecretKey(%q) = true, want an ordinary key", key)
		}
	}
	out := Map(map[string]any{"pin": "4821", "shipping": "DHL"})
	if out["pin"] != Placeholder || out["shipping"] != "DHL" {
		t.Fatalf("Map = %v, want the pin masked and shipping kept", out)
	}
}
