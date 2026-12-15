package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidatePOSCashReturnRefs(t *testing.T) {
	root := t.TempDir()
	posDir := filepath.Join(root, "development", "pos")
	if err := os.MkdirAll(posDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(posDir, "returns.json"), []byte(`[{"id":"return-1","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-1","status":"completed","payment_method_refunded":"cash","total":10}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	movementsFile := filepath.Join(posDir, "cash_movements.json")
	for _, tc := range []struct {
		name, row, want string
	}{
		{"matching return", `[{"id":"movement-1","reference_type":"return","reference_id":"return-1","movement_type":"refund","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-1","amount":10}]`, ""},
		{"wrong session", `[{"id":"movement-1","reference_type":"return","reference_id":"return-1","movement_type":"refund","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-2","amount":10}]`, "session_id"},
		{"wrong company", `[{"id":"movement-1","reference_type":"return","reference_id":"return-1","movement_type":"refund","tenant_id":"tenant-1","company_id":"company-2","register_id":"register-1","session_id":"session-1","amount":10}]`, "company_id"},
		{"missing return", `[{"id":"movement-1","reference_type":"return","reference_id":"missing","movement_type":"refund","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-1","amount":10}]`, "not found"},
		{"missing movement", `[]`, "one matching drawer refund"},
		{"wrong refund amount", `[{"id":"movement-1","reference_type":"return","reference_id":"return-1","movement_type":"refund","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-1","amount":9}]`, "one matching drawer refund"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(movementsFile, []byte(tc.row), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validatePOSCashReturnRefs(root, "development")
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q error, got %v", tc.want, err)
			}
		})
	}
}
