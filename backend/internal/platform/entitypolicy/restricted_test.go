package entitypolicy

import "testing"

func TestStripRestrictedPayloadFields_GlobalFields(t *testing.T) {
	payload := map[string]any{
		"name":          "Widget",
		"tenant_id":     "evil",
		"password_hash": "secret",
		"created_at":    "2020-01-01",
	}
	StripRestrictedPayloadFields("Product", payload)
	for _, key := range []string{"tenant_id", "password_hash", "created_at"} {
		if _, ok := payload[key]; ok {
			t.Fatalf("expected %q stripped", key)
		}
	}
	if payload["name"] != "Widget" {
		t.Fatal("expected business field preserved")
	}
}

func TestStripRestrictedPayloadFields_EntitySpecific(t *testing.T) {
	const entity = "restricted_payload_test_entity"
	Register(entity, Behavior{
		TenantScoped:     true,
		RestrictedFields: []string{"internal_score"},
	})
	payload := map[string]any{
		"name":           "Acme",
		"internal_score": 99,
		"company_id":     "c1",
	}
	StripRestrictedPayloadFields(entity, payload)
	if _, ok := payload["internal_score"]; ok {
		t.Fatal("entity-specific restricted field should be stripped")
	}
	if _, ok := payload["company_id"]; ok {
		t.Fatal("global restricted company_id should be stripped")
	}
}

func TestStripRestrictedPayloadFields_NilPayload(t *testing.T) {
	StripRestrictedPayloadFields("Product", nil) // must not panic
}
