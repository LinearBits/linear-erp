package workspacedata

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

func TestIsSecretColumn(t *testing.T) {
	for _, name := range []string{"password_hash", "pos_pin_hash", "secret", "encrypted_token", "oidc_client_secret_enc", "link_token", "manage_token", "credentials_enc", "nonce", "PIN"} {
		if !isSecretColumn(name) {
			t.Errorf("%s would be copied", name)
		}
	}
	for _, name := range []string{"is_pinned", "opinion", "tokens", "shipping_address", "company_id", "monthly_token_limit", "encounter", "iban", "bank_account_number"} {
		if isSecretColumn(name) {
			t.Errorf("%s would be left out", name)
		}
	}
}

func TestWithoutSecrets(t *testing.T) {
	for _, tc := range []struct{ name, value, kind, want string }{
		{"plain text", "The token of our thanks", "text", "The token of our thanks"},
		{"sealed text", secretbox.Prefix + "abc", "text", removedSecret},
		{"json without a secret keeps its form", `{"b": 1.10, "a": "x"}`, "jsonb", `{"b": 1.10, "a": "x"}`},
		{"a key that names a secret", `{"apiKey":"k","max_tokens":5,"n":[{"client-secret":"s"}]}`, "jsonb", `{"apiKey":"[removed]","max_tokens":5,"n":[{"client-secret":"[removed]"}]}`},
		{"an empty secret stays empty", `{"password":""}`, "jsonb", `{"password":""}`},
		{"a sealed value under a plain key", `{"value":"` + secretbox.Prefix + `abc"}`, "jsonb", `{"value":"[removed]"}`},
		{"json kept as text", `{"flow":"{\"headers\":{\"Authorization\":\"Bearer x\"}}"}`, "jsonb", `{"flow":"{\"headers\":{\"Authorization\":\"[removed]\"}}"}`},
	} {
		if got := withoutSecrets(tc.value, tc.kind); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	if got := withoutSecrets(`{"note": "`+strings.Repeat("x", 10), "jsonb"); got != removedSecret {
		t.Errorf("a value that cannot be read was copied: %s", got)
	}
}
