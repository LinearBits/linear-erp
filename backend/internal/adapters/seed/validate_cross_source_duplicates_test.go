package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateNoDuplicateIDsAcrossCompanies(t *testing.T) {
	root := t.TempDir()
	noor := filepath.Join(root, "development", "tenants", "DEV", "companies", "NOOR", "catalog")
	totsy := filepath.Join(root, "development", "tenants", "DEV", "companies", "TOTSY", "catalog")
	for _, dir := range []string{noor, totsy} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(noor, "brands.json"), []byte(`[{"id":"shared","company_id":"noor"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	totsyPath := filepath.Join(totsy, "brands.json")
	if err := os.WriteFile(totsyPath, []byte(`[{"id":"shared","company_id":"totsy"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateNoDuplicateIDs(root, DefaultSeedProfile); err == nil || !strings.Contains(err.Error(), "across seed sources") {
		t.Fatalf("expected duplicate ID, got %v", err)
	}
	if err := os.WriteFile(totsyPath, []byte(`[{"id":"totsy-brand","company_id":"totsy"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateNoDuplicateIDs(root, DefaultSeedProfile); err != nil {
		t.Fatal(err)
	}
}

func TestValidateNoDuplicateIDsAllowsSharedUserAcrossCompanies(t *testing.T) {
	root := t.TempDir()
	companies := filepath.Join(root, DefaultSeedProfile, "tenants", "DEV", "companies")
	first := filepath.Join(companies, "FIRST", "auth", "users.json")
	second := filepath.Join(companies, "SECOND", "auth", "users.json")

	for _, path := range []string{first, second} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, path, `[{"id":"shared"}]`)
	}
	if err := validateNoDuplicateIDs(root, DefaultSeedProfile); err != nil {
		t.Fatal(err)
	}

	writeJSONFile(t, second, `[{"id":"shared"},{"id":"shared"}]`)
	err := validateNoDuplicateIDs(root, DefaultSeedProfile)
	if err == nil || !strings.Contains(err.Error(), `SECOND/auth/users.json: duplicate id "shared" at index 1 (first at 0)`) {
		t.Fatalf("expected a source-specific duplicate error, got %v", err)
	}
}
