package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeHRSeedBase(t *testing.T, seedDir string) {
	t.Helper()
	profileDir := filepath.Join(seedDir, "development")
	if err := os.MkdirAll(filepath.Join(profileDir, "hr"), 0o755); err != nil {
		t.Fatalf("mkdir hr dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(profileDir, "tenant"), 0o755); err != nil {
		t.Fatalf("mkdir tenant dir: %v", err)
	}
	writeJSONFile(t, filepath.Join(seedDir, "users.json"), `[
		{"id":"u1","email":"u1@example.com","tenant_id":"t1","role_type":"viewer"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "modules.json"), `[{"id":"m1","code":"hr","name":"HR"}]`)
	writeJSONFile(t, filepath.Join(profileDir, "tenant", "tenants.json"), `[{"id":"t1","name":"Tenant 1"}]`)
	writeJSONFile(t, filepath.Join(profileDir, "tenant", "companies.json"), `[
		{"id":"c1","tenant_id":"t1","name":"Company 1"},
		{"id":"c2","tenant_id":"t1","name":"Company 2"}
	]`)
}

func TestValidateHRCompanyEmployeeRefs_FailsCrossCompanyEmployee(t *testing.T) {
	seedDir := t.TempDir()
	writeHRSeedBase(t, seedDir)
	profileDir := filepath.Join(seedDir, "development")

	writeJSONFile(t, filepath.Join(profileDir, "hr", "employees.json"), `[
		{"id":"e1","tenant_id":"t1","company_id":"c1","full_name":"Employee 1","email":"e1@example.com"},
		{"id":"e2","tenant_id":"t1","company_id":"c2","full_name":"Employee 2","email":"e2@example.com"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "hr", "attendance.json"), `[
		{"id":"att1","tenant_id":"t1","company_id":"c1","employee_id":"e2","work_date":"2026-06-01"}
	]`)

	err := validateHRCompanyEmployeeRefs(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for cross-company employee_id")
	}
	if !strings.Contains(err.Error(), "belongs to company") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}
}

func TestValidateHRCompanyEmployeeRefs_FailsDuplicateAttendanceNaturalKey(t *testing.T) {
	seedDir := t.TempDir()
	writeHRSeedBase(t, seedDir)
	profileDir := filepath.Join(seedDir, "development")

	writeJSONFile(t, filepath.Join(profileDir, "hr", "employees.json"), `[
		{"id":"e1","tenant_id":"t1","company_id":"c1","full_name":"Employee 1","email":"e1@example.com"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "hr", "attendance.json"), `[
		{"id":"att1","tenant_id":"t1","company_id":"c1","employee_id":"e1","work_date":"2026-06-01"},
		{"id":"att2","tenant_id":"t1","company_id":"c1","employee_id":"e1","work_date":"2026-06-01"}
	]`)

	err := validateHRCompanyEmployeeRefs(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for duplicate attendance natural key")
	}
	if !strings.Contains(err.Error(), "duplicate (employee_id, work_date)") {
		t.Fatalf("expected duplicate natural key error, got: %v", err)
	}
}

func TestValidateHRCompanyEmployeeRefs_PassesWhenCompanyScoped(t *testing.T) {
	seedDir := t.TempDir()
	writeHRSeedBase(t, seedDir)
	profileDir := filepath.Join(seedDir, "development")

	writeJSONFile(t, filepath.Join(profileDir, "hr", "employees.json"), `[
		{"id":"e1","tenant_id":"t1","company_id":"c1","full_name":"Employee 1","email":"e1@example.com"},
		{"id":"e2","tenant_id":"t1","company_id":"c2","full_name":"Employee 2","email":"e2@example.com"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "hr", "attendance.json"), `[
		{"id":"att1","tenant_id":"t1","company_id":"c1","employee_id":"e1","work_date":"2026-06-01"},
		{"id":"att2","tenant_id":"t1","company_id":"c2","employee_id":"e2","work_date":"2026-06-01"}
	]`)

	if err := validateHRCompanyEmployeeRefs(seedDir, "development"); err != nil {
		t.Fatalf("expected validation to pass, got: %v", err)
	}
}

func TestValidateSeedFiles_DevelopmentProfilePassesHRCompanyRefs(t *testing.T) {
	candidates := []string{
		os.Getenv("SEED_DATA_DIR"),
		filepath.Join("db", "seed", "data"),
		filepath.Join("..", "..", "..", "db", "seed", "data"),
	}
	var seedDataDir string
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(c); err == nil {
			seedDataDir = c
			break
		}
	}
	if seedDataDir == "" {
		t.Skip("seed data directory not found")
	}
	if err := validateHRCompanyEmployeeRefs(seedDataDir, "development"); err != nil {
		t.Fatalf("development seed HR company refs: %v", err)
	}
}
