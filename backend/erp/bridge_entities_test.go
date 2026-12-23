package erp

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func TestMCPEntitySecurityGuards(t *testing.T) {
	for _, blocked := range []string{"User", "user_session", "ApiKey", "OAuthToken", "tenant", "import_history", "PasswordReset", "Role", "Permission"} {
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
	if !hasInternalKeys(map[string]any{"__full_row": true}) {
		t.Fatal("expected internal __ keys to be rejected")
	}
	if hasInternalKeys(map[string]any{"status": "open"}) {
		t.Fatal("expected normal filter key to pass")
	}

	cleaned := stripMCPSecrets(map[string]any{
		"id":              "123",
		"name":            "Acme",
		"password_hash":   "x",
		"api_key":         "y",
		"webhook_secret":  "z",
		"session_token":   "t",
		"pos_pin":         "1234",
		"pin_fingerprint": "fp",
	})
	if cleaned["id"] != "123" || cleaned["name"] != "Acme" {
		t.Fatalf("safe fields lost: %+v", cleaned)
	}
	for _, forbidden := range []string{"password_hash", "api_key", "webhook_secret", "session_token", "pos_pin", "pin_fingerprint"} {
		if _, exists := cleaned[forbidden]; exists {
			t.Fatalf("secret field %q leaked", forbidden)
		}
	}
}
