package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidatePOSReconstructedTenders(t *testing.T) {
	root := t.TempDir()
	posDir := filepath.Join(root, "development", "pos")
	if err := os.MkdirAll(posDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(posDir, "sales.json"), []byte(`[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1","payment_method":"split","total":100,"amount_received":100,"change_given":0,"raw_payload":{"local_dev_split_tender_repair":{}}}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	paymentsFile := filepath.Join(posDir, "payments.json")
	for _, tc := range []struct {
		name, cardAmount, want string
	}{
		{"balanced split", "20", ""},
		{"underallocated split", "10", "do not reconcile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payments := `[{"id":"cash-1","tenant_id":"tenant-1","company_id":"company-1","reference_type":"sale","reference_id":"sale-1","payment_type":"sale_payment","payment_method":"cash","amount":80,"status":"completed"},{"id":"card-1","tenant_id":"tenant-1","company_id":"company-1","reference_type":"sale","reference_id":"sale-1","payment_type":"sale_payment","payment_method":"card","amount":` + tc.cardAmount + `,"status":"completed"}]`
			if err := os.WriteFile(paymentsFile, []byte(payments), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validatePOSReconstructedTenders(root, "development")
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
