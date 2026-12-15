package seed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSeeder_PlatformOnlyBootstrap(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("SEED_DEMO_USER_PASSWORD", "LocalTestPassword123!")
	t.Setenv("SEED_DEV_USER_PASSWORD", "LocalTestPassword123!")
	ctx := context.Background()
	db := testutil.OpenIntegrationPool(t, ctx)

	// Run development seed
	s := NewSeeder(db, "development")
	if err := s.Run(ctx); err != nil {
		t.Fatalf("seed run failed: %v", err)
	}

	var moduleCount int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM modules").Scan(&moduleCount); err != nil {
		t.Fatalf("query modules: %v", err)
	}
	if moduleCount == 0 {
		t.Error("expected at least one module after development seed")
	}
}

func isolatedSeedDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SEED_DATA_DIR", dir)
	t.Setenv("SEED_PRIVATE_DATA_DIR", "")
	return dir
}

func seedProfileDirs(t *testing.T, seedDir, profile string) string {
	profileDir := filepath.Join(seedDir, profile)
	for _, sub := range []string{"tenant", "platform", "hr"} {
		if err := os.MkdirAll(filepath.Join(profileDir, sub), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", sub, err)
		}
	}
	return profileDir
}

func seedTenantPath(profileDir, name string) string {
	return filepath.Join(profileDir, "tenant", name)
}

func seedPlatformPath(profileDir, name string) string {
	return filepath.Join(profileDir, "platform", name)
}

func seedHRPath(profileDir, name string) string {
	return filepath.Join(profileDir, "hr", name)
}

func TestValidateSeedFiles_FailsOnInvalidUserRolesJSON(t *testing.T) {
	seedDir := isolatedSeedDir(t)
	profileDir := seedProfileDirs(t, seedDir, "development")

	writeJSONFile(t, seedPlatformPath(profileDir, "users.json"), `[
		{"id":"u1","email":"u1@example.com","tenant_id":"t1"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "modules.json"), `[{"id":"m1","code":"inventory","name":"Inventory"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "tenants.json"), `[{"id":"t1","name":"Tenant 1"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "companies.json"), `[{"id":"c1","tenant_id":"t1","name":"Company 1"}]`)
	writeJSONFile(t, seedPlatformPath(profileDir, "user_roles.json"), `{`)

	err := ValidateSeedFiles(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for invalid user_roles.json")
	}
	if !strings.Contains(err.Error(), "user_roles.json: invalid JSON") {
		t.Fatalf("expected invalid JSON error, got: %v", err)
	}
}

func TestValidateSeedFiles_FailsOnUserRolesCompanyRef(t *testing.T) {
	seedDir := isolatedSeedDir(t)
	profileDir := seedProfileDirs(t, seedDir, "development")

	writeJSONFile(t, seedPlatformPath(profileDir, "users.json"), `[
		{"id":"u1","email":"u1@example.com","tenant_id":"t1"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "modules.json"), `[{"id":"m1","code":"inventory","name":"Inventory"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "tenants.json"), `[{"id":"t1","name":"Tenant 1"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "companies.json"), `[{"id":"c1","tenant_id":"t1","name":"Company 1"}]`)
	writeJSONFile(t, seedPlatformPath(profileDir, "user_roles.json"), `[
		{"id":"ur1","auth_user_id":"u1","tenant_id":"t1","company_id":"missing-company","role_type":"viewer"}
	]`)

	err := ValidateSeedFiles(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for user_roles company_id ref")
	}
	if !strings.Contains(err.Error(), "company_id") {
		t.Fatalf("expected company_id ref error, got: %v", err)
	}
}

func TestValidateSeedFiles_FailsOnUserRolesObsoleteUserIDKey(t *testing.T) {
	seedDir := isolatedSeedDir(t)
	profileDir := seedProfileDirs(t, seedDir, "development")

	writeJSONFile(t, seedPlatformPath(profileDir, "users.json"), `[
		{"id":"u1","email":"u1@example.com","tenant_id":"t1"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "modules.json"), `[{"id":"m1","code":"inventory","name":"Inventory"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "tenants.json"), `[{"id":"t1","name":"Tenant 1"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "companies.json"), `[{"id":"c1","tenant_id":"t1","name":"Company 1"}]`)
	writeJSONFile(t, seedPlatformPath(profileDir, "user_roles.json"), `[
		{"id":"ur1","auth_user_id":"u1","user_id":"u1","tenant_id":"t1","company_id":"c1","role_type":"viewer"}
	]`)

	err := ValidateSeedFiles(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for obsolete user_id in user_roles.json")
	}
	if !strings.Contains(err.Error(), "obsolete user_id") {
		t.Fatalf("expected obsolete user_id error, got: %v", err)
	}
}

func TestValidateSeedFiles_FailsOnDuplicateUsersEmployeeID(t *testing.T) {
	seedDir := isolatedSeedDir(t)
	profileDir := seedProfileDirs(t, seedDir, "development")

	writeJSONFile(t, seedPlatformPath(profileDir, "users.json"), `[
		{"id":"u1","email":"u1@example.com","tenant_id":"t1","employee_id":"e1"},
		{"id":"u2","email":"u2@example.com","tenant_id":"t1","employee_id":"e1"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "modules.json"), `[{"id":"m1","code":"inventory","name":"Inventory"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "tenants.json"), `[{"id":"t1","name":"Tenant 1"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "companies.json"), `[{"id":"c1","tenant_id":"t1","name":"Company 1"}]`)
	writeJSONFile(t, seedHRPath(profileDir, "employees.json"), `[
		{"id":"e1","tenant_id":"t1","company_id":"c1","full_name":"Employee 1","email":"e1@example.com","user_id":"u1"}
	]`)
	writeJSONFile(t, seedPlatformPath(profileDir, "user_roles.json"), `[
		{"id":"ur1","auth_user_id":"u1","tenant_id":"t1","company_id":"c1","role_type":"viewer"},
		{"id":"ur2","auth_user_id":"u2","tenant_id":"t1","company_id":"c1","role_type":"viewer"}
	]`)

	err := ValidateSeedFiles(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for duplicate users.employee_id")
	}
	if !strings.Contains(err.Error(), "employee_id") {
		t.Fatalf("expected employee_id duplicate error, got: %v", err)
	}
}

func TestValidateSeedFiles_FailsWhenUsersEmployeeLinkMissingBackReference(t *testing.T) {
	seedDir := isolatedSeedDir(t)
	profileDir := seedProfileDirs(t, seedDir, "development")

	writeJSONFile(t, seedPlatformPath(profileDir, "users.json"), `[
		{"id":"u1","email":"u1@example.com","tenant_id":"t1","employee_id":"e1"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "modules.json"), `[{"id":"m1","code":"inventory","name":"Inventory"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "tenants.json"), `[{"id":"t1","name":"Tenant 1"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "companies.json"), `[{"id":"c1","tenant_id":"t1","name":"Company 1"}]`)
	writeJSONFile(t, seedHRPath(profileDir, "employees.json"), `[
		{"id":"e1","tenant_id":"t1","company_id":"c1","full_name":"Employee 1","email":"e1@example.com","user_id":""}
	]`)
	writeJSONFile(t, seedPlatformPath(profileDir, "user_roles.json"), `[
		{"id":"ur1","auth_user_id":"u1","tenant_id":"t1","company_id":"c1","role_type":"viewer"}
	]`)

	err := ValidateSeedFiles(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for missing employees.user_id back-reference")
	}
	if !strings.Contains(err.Error(), "not linked back") {
		t.Fatalf("expected back-reference error, got: %v", err)
	}
}

func TestValidateSeedFiles_FailsOnTenantModuleCodeMismatch(t *testing.T) {
	seedDir := isolatedSeedDir(t)
	profileDir := seedProfileDirs(t, seedDir, "development")

	writeJSONFile(t, seedPlatformPath(profileDir, "users.json"), `[
		{"id":"u1","email":"u1@example.com","tenant_id":"t1"}
	]`)
	writeJSONFile(t, filepath.Join(profileDir, "modules.json"), `[
		{"id":"m1","code":"inventory","name":"Inventory"}
	]`)
	writeJSONFile(t, seedTenantPath(profileDir, "tenants.json"), `[{"id":"t1","name":"Tenant 1"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "companies.json"), `[{"id":"c1","tenant_id":"t1","name":"Company 1"}]`)
	writeJSONFile(t, seedTenantPath(profileDir, "tenant_modules.json"), `[
		{"id":"tm1","module_id":"m1","module_code":"sales"}
	]`)
	writeJSONFile(t, seedPlatformPath(profileDir, "user_roles.json"), `[
		{"id":"ur1","auth_user_id":"u1","tenant_id":"t1","company_id":"c1","role_type":"viewer"}
	]`)

	err := ValidateSeedFiles(seedDir, "development")
	if err == nil {
		t.Fatal("expected validation error for tenant_modules module_code mismatch")
	}
	if !strings.Contains(err.Error(), "module_code") {
		t.Fatalf("expected module_code mismatch error, got: %v", err)
	}
}

func TestBackfillTenantID_NoFallbackWithoutCompany(t *testing.T) {
	s := &Seeder{}
	records := []map[string]any{
		{"id": "row-1"},
	}
	out, err := s.backfillTenantID(context.Background(), "test_table", records)
	if err != nil {
		t.Fatalf("backfillTenantID returned error: %v", err)
	}
	if got := strVal(out[0]["tenant_id"]); got != "" {
		t.Fatalf("expected tenant_id to remain empty, got %q", got)
	}
}

func TestChoosePreferredUserRecord(t *testing.T) {
	existing := map[string]any{
		"id":        "u1",
		"email":     "same@example.com",
		"tenant_id": "t1",
	}
	candidate := map[string]any{
		"id":                 "u2",
		"email":              "same@example.com",
		"tenant_id":          "t1",
		"default_company_id": "c1",
	}
	chosen := choosePreferredUserRecord(existing, candidate)
	if strVal(chosen["id"]) != "u2" {
		t.Fatalf("expected scope-complete record to win, got id=%s", strVal(chosen["id"]))
	}

	existing = map[string]any{
		"id":                 "u3",
		"email":              "same@example.com",
		"tenant_id":          "t1",
		"default_company_id": "c1",
	}
	candidate = map[string]any{
		"id":        "u4",
		"email":     "same@example.com",
		"tenant_id": "t1",
	}
	chosen = choosePreferredUserRecord(existing, candidate)
	if strVal(chosen["id"]) != "u3" {
		t.Fatalf("expected scope-complete record to win on tie, got id=%s", strVal(chosen["id"]))
	}
}

func TestBuildUpsertSQL_UsesDoNothingWhenNoUpdates(t *testing.T) {
	sql := buildUpsertSQL(`"invoices"`, []string{`"id"`}, []string{"$1"}, nil)
	if !strings.Contains(sql, "DO NOTHING") {
		t.Fatalf("expected DO NOTHING SQL, got: %s", sql)
	}
	if strings.Contains(sql, "DO UPDATE SET") {
		t.Fatalf("did not expect DO UPDATE SET when updates are empty: %s", sql)
	}
}

func TestValidateUsersJSON_AllowsCaseInsensitiveDuplicateEmailForDeterministicDedup(t *testing.T) {
	raw := []map[string]any{
		{"id": "u1", "email": "Admin@Example.com", "tenant_id": "t1"},
		{"id": "u2", "email": "admin@example.com", "tenant_id": "t1"},
	}
	err := ValidateUsersJSON(raw)
	if err != nil {
		t.Fatalf("expected duplicate emails to be accepted for dedup phase, got: %v", err)
	}
}

func TestValidateUsersJSON_RejectsRoleTypeInUsersJSON(t *testing.T) {
	raw := []map[string]any{
		{"id": "u1", "email": "admin@example.com", "tenant_id": "t1", "role_type": "viewer"},
	}
	err := ValidateUsersJSON(raw)
	if err == nil || !strings.Contains(err.Error(), "role_type is not allowed") {
		t.Fatalf("expected role_type rejection, got: %v", err)
	}
}

func writeJSONFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestNewSeeder_DefaultProfile(t *testing.T) {
	s := NewSeeder(nil, "")
	if s.profile != DefaultSeedProfile {
		t.Fatalf("profile %q", s.profile)
	}
	s2 := NewSeeder(nil, "staging")
	if s2.profile != "staging" {
		t.Fatalf("profile %q", s2.profile)
	}
}

func TestSafeColumnRegexp(t *testing.T) {
	if !safeColumn.MatchString("tenant_id") || !safeColumn.MatchString("_x") {
		t.Fatal("expected valid identifiers")
	}
	if safeColumn.MatchString("1bad") || safeColumn.MatchString("a-b") {
		t.Fatal("expected invalid identifiers")
	}
}
