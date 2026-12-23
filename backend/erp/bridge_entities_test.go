package erp

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func TestMCPEntitySecurityGuards(t *testing.T) {
	for _, blocked := range []string{
		"User", "user_session", "ApiKey", "OAuthToken", "tenant", "import_history",
		"PasswordReset", "Role", "Permission", "WorkflowSecret", "Integration",
		"SystemSetting", "TenantSetting", "CompanySettings", "CustomTokenStore",
		"PartnerCredential", "WebhookDelivery", "WebhookDeliveryQueue", "IdempotencyRecord", "PosTerminal",
	} {
		if !isMCPEntityBlocked(blocked) {
			t.Fatalf("expected %q to be blocked from MCP", blocked)
		}
	}
	for _, allowed := range []string{"Customer", "SalesOrder", "Invoice", "Product", "Employee", "Ticket", "Document"} {
		if isMCPEntityBlocked(allowed) {
			t.Fatalf("expected business entity %q to be allowed in MCP", allowed)
		}
	}
	if !isMCPEntityReadOnly(entityregistry.EntityDefinition{CanonicalName: "AuditLog"}) {
		t.Fatal("expected AuditLog to stay read-only")
	}
	if !isMCPEntityReadOnly(entityregistry.EntityDefinition{CanonicalName: "AuditEntry"}) {
		t.Fatal("expected AuditEntry to stay read-only")
	}
	if !hasInternalKeys(map[string]any{"__full_row": true}) {
		t.Fatal("expected internal __ keys to be rejected")
	}
	if hasInternalKeys(map[string]any{"status": "open"}) {
		t.Fatal("expected normal filter key to pass")
	}

	cleaned := stripMCPSecrets(map[string]any{
		"id":              "123",
		"name":            "Acme",
		"token_count":     42,
		"password_hash":   "x",
		"api_key":         "y",
		"webhook_secret":  "z",
		"session_token":   "t",
		"pos_pin":         "1234",
		"pin_fingerprint": "fp",
		"metadata": map[string]any{
			"note":      "safe",
			"apiKey":    "nested-secret",
			"botToken":  "nested-token",
			"nestedArr": []any{map[string]any{"clientSecret": "drop", "label": "keep"}},
		},
	})
	if cleaned["id"] != "123" || cleaned["name"] != "Acme" || cleaned["token_count"] != 42 {
		t.Fatalf("safe fields lost: %+v", cleaned)
	}
	for _, forbidden := range []string{"password_hash", "api_key", "webhook_secret", "session_token", "pos_pin", "pin_fingerprint"} {
		if _, exists := cleaned[forbidden]; exists {
			t.Fatalf("secret field %q leaked", forbidden)
		}
	}
	meta := cleaned["metadata"].(map[string]any)
	if meta["note"] != "safe" {
		t.Fatalf("nested safe field lost: %+v", meta)
	}
	if _, exists := meta["apiKey"]; exists {
		t.Fatal("nested camelCase apiKey leaked")
	}
	if _, exists := meta["botToken"]; exists {
		t.Fatal("nested camelCase botToken leaked")
	}
	arrItem := meta["nestedArr"].([]any)[0].(map[string]any)
	if arrItem["label"] != "keep" {
		t.Fatalf("nested slice safe field lost: %+v", arrItem)
	}
	if _, exists := arrItem["clientSecret"]; exists {
		t.Fatal("nested slice clientSecret leaked")
	}
}
