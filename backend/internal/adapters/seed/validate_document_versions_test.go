package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateDocumentVersionScope(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "development", "tenants", "DEV", "companies", "CO", "ops")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "documents.json"), []byte(`[{"id":"doc","tenant_id":"tenant","company_id":"company"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	versionPath := filepath.Join(dir, "document_versions.json")
	if err := os.WriteFile(versionPath, []byte(`[{"id":"version","document_id":"doc"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateDocumentVersionScope(root, DefaultSeedProfile); err == nil || !strings.Contains(err.Error(), "scope differs") {
		t.Fatalf("expected scope mismatch, got %v", err)
	}
	if err := os.WriteFile(versionPath, []byte(`[{"id":"version","document_id":"doc","tenant_id":"tenant","company_id":"company"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateDocumentVersionScope(root, DefaultSeedProfile); err != nil {
		t.Fatal(err)
	}
}
