package seed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestComputeSeedFilesChecksum_IncludesNestedSources(t *testing.T) {
	seedDir := t.TempDir()
	profile := "development"
	tenantDir := filepath.Join(seedDir, profile, "tenants", "DEV", "companies", "ACME")
	nestedFile := filepath.Join(tenantDir, "catalog", "products.json")
	if err := os.MkdirAll(filepath.Dir(nestedFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedFile, []byte(`[{"id":"p1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	commonMods := filepath.Join(seedDir, "development", "modules.json")
	if err := os.MkdirAll(filepath.Dir(commonMods), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(commonMods, []byte(`[{"id":"m1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}

	withNested, err := ComputeSeedFilesChecksum(seedDir, profile)
	if err != nil {
		t.Fatal(err)
	}
	if withNested == "" {
		t.Fatal("expected non-empty checksum with nested files")
	}

	if err := os.Remove(nestedFile); err != nil {
		t.Fatal(err)
	}
	withoutNested, err := ComputeSeedFilesChecksum(seedDir, profile)
	if err != nil {
		t.Fatal(err)
	}
	if withoutNested == withNested {
		t.Fatal("checksum should change when nested tenant/company file is removed")
	}
}
