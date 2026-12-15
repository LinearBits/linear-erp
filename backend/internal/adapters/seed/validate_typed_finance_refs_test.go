package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateFinanceTypedReferences(t *testing.T) {
	root := t.TempDir()
	financeDir := filepath.Join(root, "development", "finance")
	posDir := filepath.Join(root, "development", "pos")
	for _, dir := range []string{financeDir, posDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(posDir, "sales.json"), []byte(`[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	journalFile := filepath.Join(financeDir, "journals.json")
	if err := os.WriteFile(journalFile, []byte(`[{"id":"journal-1","reference_type":"sale","reference_id":"missing","tenant_id":"tenant-1","company_id":"company-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateFinanceTypedReferences(root, "development"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing sale reference, got %v", err)
	}
	if err := os.WriteFile(journalFile, []byte(`[{"id":"journal-1","reference_type":"sale","reference_id":"sale-1","tenant_id":"tenant-1","company_id":"company-2"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateFinanceTypedReferences(root, "development"); err == nil || !strings.Contains(err.Error(), "company_id") {
		t.Fatalf("expected company mismatch, got %v", err)
	}
	if err := os.WriteFile(journalFile, []byte(`[{"id":"journal-1","reference_type":"sale","reference_id":"sale-1","tenant_id":"tenant-1","company_id":"company-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateFinanceTypedReferences(root, "development"); err != nil {
		t.Fatalf("matching sale reference: %v", err)
	}
}
