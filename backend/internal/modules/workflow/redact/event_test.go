package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

// employeeRow is an employees row as the CRUD repository returns it
// (RETURNING row_to_json(employees.*)) and the record events carry it.
func employeeRow() map[string]any {
	return map[string]any{
		"id": "emp-7", "tenant_id": "t1", "company_id": "c1", "entity_type": "Employee", "entity_name": "Employee",
		"employee_number": "EMP-0007", "full_name": "Salma Adel", "email": "salma@noor.test", "job_title": "Cashier",
		"department_id": "dep-1", "hire_date": "2026-10-12", "employment_status": "active", "pos_role": "cashier",
		"user_id": "u-7", "phone": "+20100", "barcode": "EMP0007",
		"pos_pin_hash":           "$2a$10$pinhashpinhashpinhash",
		"badge_id":               "BADGE-SECRET-77",
		"social_security_number": "SSN-29801011234567",
		"bank_account_number":    "EG380019000500000000263180002",
		"bank_name":              "NBE-BANK-NAME",
		"tax_id":                 "TAX-EMP-555",
		"salary":                 9500.25,
		"salary_type":            "monthly-SALTYPE",
		"hourly_rate":            61.75,
	}
}

var employeeSecrets = map[string]string{
	"pos_pin_hash": "pinhashpinhash", "badge_id": "BADGE-SECRET-77", "social_security_number": "SSN-2980",
	"bank_account_number": "EG38001900", "bank_name": "NBE-BANK-NAME", "tax_id": "TAX-EMP-555",
	"salary": "9500.25", "salary_type": "SALTYPE", "hourly_rate": "61.75",
}

func assertNoEmployeeSecrets(t *testing.T, got map[string]any) {
	t.Helper()
	encoded, _ := json.Marshal(got)
	for key, value := range employeeSecrets {
		if _, ok := got[key]; ok {
			t.Errorf("%s reached the payload: %v", key, got[key])
		}
		if strings.Contains(string(encoded), value) {
			t.Errorf("value of %s reached the payload: %s", key, encoded)
		}
	}
}

func TestEventPayload_EmployeeRowLosesSecretsAndCompensation(t *testing.T) {
	row := employeeRow()
	got := EventPayload(row)
	assertNoEmployeeSecrets(t, got)
	for _, key := range []string{"id", "full_name", "email", "job_title", "employee_number", "hire_date", "employment_status", "pos_role", "user_id", "barcode", "entity_type"} {
		if got[key] != row[key] {
			t.Errorf("%s = %v, want %v kept", key, got[key], row[key])
		}
	}
	if _, ok := row["pos_pin_hash"]; !ok {
		t.Fatal("the event's own payload was modified")
	}
}

func TestEventPayload_NestedRecords(t *testing.T) {
	got := EventPayload(map[string]any{
		"entity_type": "PayrollRun",
		"total":       "120000.00",
		"employee":    employeeRow(),
		"lines":       []any{map[string]any{"employee_id": "emp-7", "salary": 9500, "employee": map[string]any{"bank_account_number": "EG38001900", "full_name": "Salma"}}},
		"rows":        []map[string]any{employeeRow()},
		"payment":     map[string]any{"card_number": "4111111111111111", "cvv": "123", "card_last4": "1111", "iban": "EG38001900"},
		"user":        map[string]any{"password_hash": "$argon2id$x", "totp_secret": "JBSWY3DP", "api_key": "k-1", "email": "a@b.test"},
	})
	encoded, _ := json.Marshal(got)
	for _, leaked := range []string{"pinhashpinhash", "SSN-2980", "EG38001900", "BADGE-SECRET-77", "4111111111111111", `"123"`, "argon2id", "JBSWY3DP", "k-1", "TAX-EMP-555", "61.75"} {
		if strings.Contains(string(encoded), leaked) {
			t.Errorf("%s leaked: %s", leaked, encoded)
		}
	}
	// Pay outside an employee record is the record's own business (a payroll
	// line's amount), and non-secret fields survive at every depth.
	for _, kept := range []string{`"salary":9500`, `"total":"120000.00"`, `"card_last4":"1111"`, `"email":"a@b.test"`, `"full_name":"Salma"`, `"full_name":"Salma Adel"`} {
		if !strings.Contains(string(encoded), kept) {
			t.Errorf("%s was dropped: %s", kept, encoded)
		}
	}
}

func TestIsEventSecretKey(t *testing.T) {
	for _, key := range []string{
		"password_hash", "pin_hash", "pos_pin_hash", "key_hash", "pin", "pos_pin", "pin_code", "badge_id",
		"social_security_number", "ssn", "employee_ssn", "national_id", "passport_number",
		"bank_account_number", "bankAccount", "iban", "routing_number", "card_number", "cvv", "card_cvc",
		"access_token", "refresh_token", "invitation_token", "password_reset_token", "api_key", "client_secret",
		"webhook_secret", "totp_secret", "salt", "otp", "Authorization",
	} {
		if !IsEventSecretKey(key) {
			t.Errorf("%s is a secret", key)
		}
	}
	for _, key := range []string{
		"name", "full_name", "email", "phone", "shipping_address", "shipping_cost", "status", "total", "tax_id",
		"tax_amount", "salary", "account_id", "card_last4", "barcode", "sku", "company", "business_name",
		"payment_method", "max_tokens", "employee_number", "spinach_qty",
	} {
		if IsEventSecretKey(key) {
			t.Errorf("%s is not a secret", key)
		}
	}
}
