package seed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.json")
	if fileExists(path) {
		t.Fatal("missing file should be false")
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !fileExists(path) {
		t.Fatal("existing file should be true")
	}
}

func TestCountSeedRecordsAndChecksum(t *testing.T) {
	dir := isolatedSeedDir(t)
	prof := filepath.Join(dir, "development")
	tenantAuth := filepath.Join(prof, "tenants", "T1", "auth")
	for _, p := range []string{prof, tenantAuth} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	users := `[{"email":"a@test.com"}]`
	platformUsers := `[{"email":"platform@test.com"}]`
	modules := `[{"id":"m1","code":"sales"}]`
	if err := os.WriteFile(filepath.Join(tenantAuth, "users.json"), []byte(users), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prof, "platform"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prof, "platform", "users.json"), []byte(platformUsers), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prof, "modules.json"), []byte(modules), 0o644); err != nil {
		t.Fatal(err)
	}

	u, m, err := CountSeedRecords(dir, "development")
	if err != nil {
		t.Fatal(err)
	}
	if u != 2 || m != 1 {
		t.Fatalf("counts u=%d m=%d", u, m)
	}
	sum, err := ComputeSeedFilesChecksum(dir, "development")
	if err != nil {
		t.Fatal(err)
	}
	if sum == "" || len(sum) != 64 {
		t.Fatalf("expected sha256 hex, got %q", sum)
	}
	// Stable across calls.
	if sum2, err := ComputeSeedFilesChecksum(dir, "development"); err != nil || sum2 != sum {
		t.Fatal("checksum should be stable")
	}
	if err := os.WriteFile(filepath.Join(prof, "modules.json"), []byte(`{invalid`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CountSeedRecords(dir, "development"); err == nil {
		t.Fatal("invalid module seed must fail metadata counting")
	}
}

func TestSeedMetadataRejectsMissingFiles(t *testing.T) {
	dir := isolatedSeedDir(t)
	if _, _, err := CountSeedRecords(dir, "development"); err == nil {
		t.Fatal("missing seed files must fail metadata counting")
	}
	if _, err := ComputeSeedFilesChecksum(dir, "development"); err == nil {
		t.Fatal("missing seed files must fail checksum calculation")
	}
}
