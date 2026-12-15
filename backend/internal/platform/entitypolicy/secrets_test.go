package entitypolicy

import "testing"

func TestStripSecretFieldsDropsSecretsKeepsBusinessData(t *testing.T) {
	row := map[string]any{
		"password_hash": "digest", "key_hash": "digest", "pos_pin_hash": "digest",
		"client_secret": "s", "webhook_secret": "s", "totp_secret": "s", "secret": "s",
		"oidc_client_secret_enc": "s", "invitation_token": "t",
		"key_prefix": "lb_12345678", "tax_id": "VAT-1", "account_number": "123", "routing_number": "456",
		"display_name": "Pat", "mobile": "555",
	}
	StripSecretFields(row)
	for _, k := range []string{"password_hash", "key_hash", "pos_pin_hash", "client_secret", "webhook_secret", "totp_secret", "secret", "oidc_client_secret_enc", "invitation_token"} {
		if _, ok := row[k]; ok {
			t.Errorf("%s must be stripped", k)
		}
	}
	for _, k := range []string{"key_prefix", "tax_id", "account_number", "routing_number", "display_name", "mobile"} {
		if _, ok := row[k]; !ok {
			t.Errorf("%s must be kept", k)
		}
	}
	if _, ok := row["full_name"]; ok {
		t.Error("no alias fields may be synthesized")
	}
}

func TestStripSecretFieldsListCopiesRows(t *testing.T) {
	shared := map[string]any{"id": "1", "password_hash": "digest"}
	out := StripSecretFieldsList([]map[string]any{shared, nil})
	if len(out) != 1 {
		t.Fatalf("expected nil rows dropped, got %d rows", len(out))
	}
	if _, ok := out[0]["password_hash"]; ok {
		t.Fatal("secret must be stripped from the copy")
	}
	if _, ok := shared["password_hash"]; !ok {
		t.Fatal("input row must not be mutated")
	}
}

func TestAppointmentManageTokenIsASecret(t *testing.T) {
	if !IsSecretField("manage_token") {
		t.Fatal("an appointment's manage token reschedules the booking; it must never leave the server")
	}
}
