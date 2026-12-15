package seed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestForEachMergedSeedItemsPropagatesReadErrors(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "development", "catalog", "products.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`[{"id":`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := forEachMergedSeedItems(root, DefaultSeedProfile, "catalog/products.json", "products.json", func(int, map[string]any) error { return nil }); err == nil {
		t.Fatal("expected malformed seed source to fail validation")
	}
	if err := forEachMergedSeedItems(root, DefaultSeedProfile, "catalog/brands.json", "brands.json", func(int, map[string]any) error { return nil }); err != nil {
		t.Fatalf("optional missing source: %v", err)
	}
}
