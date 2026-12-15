package seed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeedReadersRejectInvalidTenantScope(t *testing.T) {
	root := t.TempDir()
	profileDir := filepath.Join(root, DefaultSeedProfile)
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileDir, "tenants"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMergedJSON(root, DefaultSeedProfile, "modules.json"); err == nil || !strings.Contains(err.Error(), "tenant seed scopes") {
		t.Fatalf("LoadMergedJSON error = %v, want tenant scope error", err)
	}
	if _, err := loadAllUsers(root, DefaultSeedProfile); err == nil || !strings.Contains(err.Error(), "tenant seed scopes") {
		t.Fatalf("loadAllUsers error = %v, want tenant scope error", err)
	}
	if _, err := buildSeedUserIDToEmail(root, DefaultSeedProfile); err == nil || !strings.Contains(err.Error(), "tenant seed scopes") {
		t.Fatalf("buildSeedUserIDToEmail error = %v, want tenant scope error", err)
	}
	t.Setenv("SEED_DATA_DIR", root)
	if err := NewSeeder(nil, DefaultSeedProfile).LinkEmployeeUsers(context.Background()); err == nil || !strings.Contains(err.Error(), "tenant seed scopes") {
		t.Fatalf("LinkEmployeeUsers error = %v, want tenant scope error", err)
	}
}

func TestSeedReadersRejectInvalidCompanyScope(t *testing.T) {
	root := t.TempDir()
	tenantDir := filepath.Join(root, DefaultSeedProfile, "tenants", "tenant_one")
	if err := os.MkdirAll(tenantDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tenantDir, "companies"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMergedJSON(root, DefaultSeedProfile, "modules.json"); err == nil || !strings.Contains(err.Error(), "company seed scopes") {
		t.Fatalf("LoadMergedJSON error = %v, want company scope error", err)
	}
	if _, err := discoverStubSeedSteps(root, DefaultSeedProfile); err == nil || !strings.Contains(err.Error(), "company seed scopes") {
		t.Fatalf("discoverStubSeedSteps error = %v, want company scope error", err)
	}
}

func TestSeederRunRejectsMissingProfileCatalog(t *testing.T) {
	t.Setenv("SEED_DATA_DIR", t.TempDir())
	seeder := NewSeeder(nil, ProductionSeedProfile)
	seeder.DryRun = true
	if err := seeder.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "load modules seed") {
		t.Fatalf("Run error = %v, want missing modules seed error", err)
	}
}
