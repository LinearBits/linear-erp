package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateSeedFileCoverage(t *testing.T) {
	root := t.TempDir()
	write := func(name string) {
		t.Helper()
		path := filepath.Join(root, "development", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("[]"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("catalog/products.json")
	write("tenants/DEV/companies/NOOR-SHOP/pos/sales.json")
	write("platform/industry_packs.json")
	write("crm/customer_loyalties.json")
	write("stub/custom/audit_seed_probe.json")
	steps, err := seedStepsFromRoot(root, "development")
	if err != nil {
		t.Fatal(err)
	}
	foundStub := false
	for _, step := range steps {
		if step.FileName == "stub/custom/audit_seed_probe.json" {
			foundStub = true
			break
		}
	}
	if !foundStub {
		t.Fatal("seed steps ignored the supplied root's stub fixture")
	}
	if err := validateSeedFileCoverage(root, "development"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "development", "crm", "customer_loyalties.json"), []byte(`[{}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateSeedFileCoverage(root, "development"); err == nil || !strings.Contains(err.Error(), "reserved seed fixture") {
		t.Fatalf("nonempty reserved fixture was accepted: %v", err)
	}
	write("crm/customer_loyalties.json")
	write("tenants/DEV/companies/NOOR-SHOP/pos/unlisted.json")
	if err := validateSeedFileCoverage(root, "development"); err == nil || !strings.Contains(err.Error(), "pos/unlisted.json") {
		t.Fatalf("unlisted fixture was accepted: %v", err)
	}
}
