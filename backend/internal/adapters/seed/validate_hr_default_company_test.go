package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateUserEmployeeLinkMatchesDefaultCompany(t *testing.T) {
	root := t.TempDir()
	companyDir := filepath.Join(root, "development", "tenants", "T", "companies", "C")
	for _, name := range []string{"auth", "hr"} {
		if err := os.MkdirAll(filepath.Join(companyDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(companyDir, "auth", "users.json"), []byte(`[{"id":"user","email":"user@example.test","default_company_id":"home","employee_id":"employee"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	employeePath := filepath.Join(companyDir, "hr", "employees.json")
	if err := os.WriteFile(employeePath, []byte(`[{"id":"employee","user_id":"user","company_id":"other"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateUserEmployeeLinks(root, DefaultSeedProfile); err == nil || !strings.Contains(err.Error(), "different company") {
		t.Fatalf("expected default company mismatch, got %v", err)
	}
	if err := os.WriteFile(employeePath, []byte(`[{"id":"employee","user_id":"user","company_id":"home"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateUserEmployeeLinks(root, DefaultSeedProfile); err != nil {
		t.Fatal(err)
	}
	otherAuthDir := filepath.Join(root, "development", "tenants", "T", "companies", "OTHER", "auth")
	if err := os.MkdirAll(otherAuthDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherAuthDir, "users.json"), []byte(`[{"id":"user","email":"user@example.test","default_company_id":"home","employee_id":"employee"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateUserEmployeeLinks(root, DefaultSeedProfile); err != nil {
		t.Fatalf("same user in another company seed source: %v", err)
	}
}
