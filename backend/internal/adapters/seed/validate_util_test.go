package seed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStrVal(t *testing.T) {
	t.Parallel()
	if strVal(nil) != "" || strVal("x") != "x" || strVal(1) != "" {
		t.Fatal("strVal mismatch")
	}
}

func TestFloatVal(t *testing.T) {
	t.Parallel()
	v, ok := floatVal(1.5)
	if !ok || v != 1.5 {
		t.Fatalf("float64: v=%v ok=%v", v, ok)
	}
	v, ok = floatVal("2.25")
	if !ok || v != 2.25 {
		t.Fatalf("string: v=%v ok=%v", v, ok)
	}
	if _, ok = floatVal("bad"); ok {
		t.Fatal("expected invalid string")
	}
}

func TestIsValidSeedDate(t *testing.T) {
	t.Parallel()
	if !isValidSeedDate(nil) || !isValidSeedDate("") {
		t.Fatal("nil/empty should be valid")
	}
	if !isValidSeedDate("2024-06-01") || !isValidSeedDate("2024-06-01T12:00:00Z") {
		t.Fatal("expected valid dates")
	}
	if isValidSeedDate(123) || isValidSeedDate("not-a-date") {
		t.Fatal("expected invalid")
	}
}

func TestLoadIDSetMerged_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "development", "bad.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := loadIDSetMerged(dir, "development", "bad.json")
	if err == nil {
		t.Fatal("expected JSON error")
	}
}

func TestLoadIDSetMerged_ValidIDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "development", "items.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := `[{"id":"a1"},{"id":"a2"},{"id":""},{"name":"no-id"}]`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadIDSetMerged(dir, "development", "items.json")
	if err != nil {
		t.Fatal(err)
	}
	if !got["a1"] || !got["a2"] || got[""] || len(got) != 2 {
		t.Fatalf("unexpected set: %#v", got)
	}
}

func TestLoadIDSetMerged_NotExist(t *testing.T) {
	got, err := loadIDSetMerged(t.TempDir(), "development", "missing.json")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("expected nil map, got %#v", got)
	}
}

func TestLoadCompanyTenantMapMerged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "development", "companies.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := `[{"id":"c1","tenant_id":"t1"},{"id":"c2","tenant_id":"t2"}]`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := loadCompanyTenantMapMerged(dir, "development", "companies.json")
	if err != nil {
		t.Fatal(err)
	}
	if m["c1"] != "t1" || m["c2"] != "t2" {
		t.Fatalf("unexpected map: %#v", m)
	}
}
