package logging

import (
	"encoding/json"
	"strings"
	"testing"
)

// The spelling of a key must not decide whether its value is logged.
func TestSecretKeysAreRedactedInEverySpelling(t *testing.T) {
	for _, key := range []string{
		"pin", "PIN", "pin_hash", "till_pin", "user_pin", "employeePin", "userPin", "tillPin", "managerPin", "pinCode", "posPinHash",
		"otp", "OTP", "loginOtp", "otp_code", "ssn", "SSN", "employeeSsn",
		"national_id", "nationalId", "iban", "IBAN", "card_number", "cardNumber", "creditCard", "cvv",
		"mfa_secret", "totp_secret", "refresh_token", "refreshToken", "client_secret", "clientSecret",
		"webhook_secret", "signing_secret", "access_key", "accessKey", "privateKey", "signingKey",
		"accountNumber", "x-api-key", "X-API-Key", "passcode", "passphrase", "recovery_codes", "recoveryCodes",
		"password", "newPassword", "Authorization", "phone", "customerEmail", "taxId",
	} {
		if !IsSensitiveKey(key) {
			t.Errorf("%s is logged in the clear", key)
		}
	}
}

// Ordinary fields that contain a secret-looking fragment stay readable.
func TestOrdinaryKeysAreNotRedacted(t *testing.T) {
	for _, key := range []string{
		"business_name", "businessName", "className", "process_name", "shipping_city", "shippingCity",
		"closing_balance", "opening_balance", "hotpink", "spinner", "pinned", "is_pinned", "mapping", "id",
		"product_id", "invoice_number", "sku", "barcode", "status", "quantity", "total", "notes", "ottoman",
	} {
		if IsSensitiveKey(key) {
			t.Errorf("%s is redacted", key)
		}
	}
}

func TestSecretsInFreeTextAreMasked(t *testing.T) {
	for _, text := range []string{
		"login failed pin=48261357 for till 3",
		`{"otp": "481516"} rejected`,
		"ssn: 123-45-6789 on file",
		"upstream said x-api-key: sk_live_abcdef123456",
		"private_key=MIIEvQIBADANBgkqh",
		"passcode=998877",
	} {
		got := RedactString(text)
		for _, secret := range []string{"48261357", "481516", "123-45-6789", "sk_live_abcdef123456", "MIIEvQIBADANBgkqh", "998877"} {
			if strings.Contains(text, secret) && strings.Contains(got, secret) {
				t.Errorf("%q still shows %q: %q", text, secret, got)
			}
		}
	}
	// A word that merely contains the short name is not a secret.
	if got := RedactString("spin=fast shipping: express"); got != "spin=fast shipping: express" {
		t.Errorf("ordinary text was changed: %q", got)
	}
}

// Ids, codes and amounts are data, not phone numbers; phone numbers, emails and
// card numbers in free text are still masked.
func TestIdsCodesAndAmountsKeepTheirDigits(t *testing.T) {
	row := RedactMap(map[string]any{
		"id":              "51dcd321-0f0a-4c1e-9b3d-7a1b2c3db3db",
		"barcode":         "10023456",
		"sku":             "1002345",
		"employee_number": "20260017",
		"order_no":        "0001234",
		"reference":       "PO-0001234",
		"invoice_number":  "INV-2026-0001234",
		"unit_price":      "1250.5000",
		"quantity":        "250000.5000",
		"total":           "1234567.89",
		"notes":           "Call the driver on +20 100 123 4567 or 01001234567 about PO-0001234, total 1250.5000",
	})
	for key, want := range map[string]string{
		"id": "51dcd321-0f0a-4c1e-9b3d-7a1b2c3db3db", "barcode": "10023456", "sku": "1002345",
		"employee_number": "20260017", "order_no": "0001234", "reference": "PO-0001234",
		"invoice_number": "INV-2026-0001234", "unit_price": "1250.5000", "quantity": "250000.5000", "total": "1234567.89",
	} {
		if row[key] != want {
			t.Errorf("%s = %v, want %q kept", key, row[key], want)
		}
	}
	notes, _ := row["notes"].(string)
	if strings.Contains(notes, "100 123 4567") || strings.Contains(notes, "01001234567") {
		t.Errorf("phone numbers in free text must stay masked: %q", notes)
	}
	if !strings.Contains(notes, "PO-0001234") || !strings.Contains(notes, "1250.5000") {
		t.Errorf("a document number and an amount in free text were cut: %q", notes)
	}
	for _, text := range []string{"paid by card 4111 1111 1111 1111", "write to nour@example.test", "id=12345678 failed", "order_no: 0001234 shipped"} {
		got := RedactString(text)
		if strings.Contains(got, "4111 1111 1111 1111") || strings.Contains(got, "nour@example.test") {
			t.Errorf("%q: %q", text, got)
		}
		if strings.Contains(text, "id=12345678") && !strings.Contains(got, "12345678") {
			t.Errorf("a labelled id was cut: %q", got)
		}
		if strings.Contains(text, "0001234 shipped") && !strings.Contains(got, "0001234") {
			t.Errorf("a labelled number was cut: %q", got)
		}
	}
}

// A secret nested in a typed map, a slice of maps or a struct is found too.
func TestNestedTypedValuesAreWalked(t *testing.T) {
	type request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Note     string `json:"note"`
	}
	out := RedactMap(map[string]any{
		"headers": map[string]string{"X-API-Key": "sk_live_1", "Accept": "json"},
		"lines":   []map[string]any{{"sku": "A1", "cardNumber": "4111111111111111"}},
		"tags":    []string{"vip", "write to nour@example.test"},
		"request": request{Email: "nour@example.test", Password: "hunter22", Note: "ok"},
		"pointer": &request{Password: "hunter33"},
		"count":   3,
	})
	raw, _ := json.Marshal(out)
	for _, leak := range []string{"sk_live_1", "4111111111111111", "nour@example.test", "hunter22", "hunter33"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("%q survived in %s", leak, raw)
		}
	}
	for _, kept := range []string{`"Accept":"json"`, `"sku":"A1"`, `"vip"`, `"note":"ok"`, `"count":3`} {
		if !strings.Contains(string(raw), kept) {
			t.Errorf("%s was lost in %s", kept, raw)
		}
	}
}
