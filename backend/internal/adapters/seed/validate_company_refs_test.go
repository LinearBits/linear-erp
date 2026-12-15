package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateCompanySeedRefs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "development", "tenants", "DEV", "companies", "SHOP", "catalog")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "brands.json"), []byte(`[{"id":"brand","tenant_id":"tenant","company_id":"other"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	productPath := filepath.Join(dir, "products.json")
	if err := os.WriteFile(productPath, []byte(`[{"id":"product","tenant_id":"tenant","company_id":"shop","brand_id":"brand"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateCompanySeedRefs(root, DefaultSeedProfile); err == nil || !strings.Contains(err.Error(), "different tenant/company") {
		t.Fatalf("expected company mismatch, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "brands.json"), []byte(`[{"id":"brand","tenant_id":"tenant","company_id":"shop"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateCompanySeedRefs(root, DefaultSeedProfile); err != nil {
		t.Fatal(err)
	}
}
