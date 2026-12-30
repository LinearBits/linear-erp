package seed

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoDetectSeedDataDirKeepsPublicRootWithPrivateUsers(t *testing.T) {
	repo := t.TempDir()
	root := filepath.Join(repo, "backend", "db", "seed", "data")
	nested := filepath.Join(repo, "backend", "internal", "package")
	overlay := t.TempDir()
	auth := filepath.Join(overlay, "development", "tenants", "example", "auth")
	for _, dir := range []string{root, nested, auth} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(auth, "users.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEED_DATA_DIR", filepath.Join(repo, "absent"))
	t.Setenv("SEED_PRIVATE_DATA_DIR", overlay)
	t.Chdir(nested)
	got, err := AutoDetectSeedDataDir("development")
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err = filepath.EvalSymlinks(got)
	if err != nil || got != want {
		t.Fatalf("seed root %q, want %q (error %v)", got, want, err)
	}
}

func TestResolveUsersJSONPath_PrefersProfileFile(t *testing.T) {
	td := isolatedSeedDir(t)
	profDir := filepath.Join(td, "development")
	tenantAuth := filepath.Join(profDir, "tenants", "T1", "auth")
	if err := os.MkdirAll(tenantAuth, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tenantAuth, "users.json"), []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	commonDir := filepath.Join(td, "common")
	if err := os.MkdirAll(commonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(commonDir, "users.json"), []byte(`["common"]`), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := ResolveUsersJSONPath(td, "development")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, filepath.Join("tenants", "T1", "auth", "users.json")) {
		t.Fatalf("expected tenant auth users.json, got %s", p)
	}
}

func TestResolveUsersJSONPath_PlatformFallback(t *testing.T) {
	td := isolatedSeedDir(t)
	platformDir := filepath.Join(td, "development", "platform")
	if err := os.MkdirAll(platformDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(platformDir, "users.json"), []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := ResolveUsersJSONPath(td, "development")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(filepath.Dir(p)) != "platform" {
		t.Fatalf("expected platform/users.json fallback, got %s", p)
	}
}

func TestValidateDevelopmentSeedProfile(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "db", "seed", "data")
	if err := ValidateSeedFiles(dir, "development"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateProductionSeedProfile(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "db", "seed", "data")
	if err := ValidateSeedFiles(dir, ProductionSeedProfile); err != nil {
		t.Fatal(err)
	}
	users, err := loadAllUsers(dir, ProductionSeedProfile)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if !isLinearBitsMemberRecord(u) || strVal(u["password"]) != "" || strVal(u["seed_role"]) != "" {
			t.Fatalf("production seed user %v must be a LinearBits member account without a password", u["id"])
		}
	}
}

func TestListProfilesIncludesDevelopmentAndProduction(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "db", "seed", "data")
	profiles, err := ListProfiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{DefaultSeedProfile: false, ProductionSeedProfile: false}
	for _, p := range profiles {
		if _, ok := want[p]; ok {
			want[p] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Fatalf("ListProfiles missing %q (got %v)", name, profiles)
		}
	}
}

func TestResolveProfile_DefaultsFromAppEnv(t *testing.T) {
	tests := []struct {
		appEnv, seedProfile, want string
	}{
		{"development", "", DefaultSeedProfile},
		{"test", "", DefaultSeedProfile},
		{"production", "", ProductionSeedProfile},
		{"staging", "", ProductionSeedProfile},
		// A missing or unknown APP_ENV counts as production.
		{"", "", ProductionSeedProfile},
		{"prod", "", ProductionSeedProfile},
		{"production", DefaultSeedProfile, DefaultSeedProfile},
		{"development", ProductionSeedProfile, ProductionSeedProfile},
	}
	for _, tc := range tests {
		t.Run(tc.appEnv+"/"+tc.seedProfile, func(t *testing.T) {
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("SEED_PROFILE", tc.seedProfile)
			if got := ResolveProfile(); got != tc.want {
				t.Fatalf("APP_ENV=%q SEED_PROFILE=%q: got %q, want %q", tc.appEnv, tc.seedProfile, got, tc.want)
			}
		})
	}
}

func TestCheckProfileAllowed(t *testing.T) {
	tests := []struct {
		appEnv, profile string
		allowed         bool
	}{
		{"development", DefaultSeedProfile, true},
		{"production", ProductionSeedProfile, true},
		{"production", DefaultSeedProfile, false},
		{"staging", DefaultSeedProfile, false},
		{"", DefaultSeedProfile, false},
	}
	for _, tc := range tests {
		t.Run(tc.appEnv+"/"+tc.profile, func(t *testing.T) {
			t.Setenv("APP_ENV", tc.appEnv)
			if err := CheckProfileAllowed(tc.profile); (err == nil) != tc.allowed {
				t.Fatalf("APP_ENV=%q profile=%q: err = %v, allowed %v", tc.appEnv, tc.profile, err, tc.allowed)
			}
		})
	}
}

func TestResolveDevEmployeePIN(t *testing.T) {
	tests := []struct {
		appEnv, seedProfile, pinEnv, want string
	}{
		{"development", "", "", "1234"},
		{"development", ProductionSeedProfile, "", ""},
		{"production", "", "", ""},
		{"production", DefaultSeedProfile, "", ""},
		{"production", DefaultSeedProfile, "8642", "8642"},
		{"development", "", "8642", "8642"},
		{"production", "", "8642", ""},
		{"development", ProductionSeedProfile, "8642", ""},
	}
	for _, tc := range tests {
		t.Run(tc.appEnv+"/"+tc.seedProfile+"/"+tc.pinEnv, func(t *testing.T) {
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("SEED_PROFILE", tc.seedProfile)
			t.Setenv("SEED_DEV_EMPLOYEE_PIN", tc.pinEnv)
			if got := ResolveDevEmployeePIN(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProductionCatalogFilesMatchDevelopment(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "db", "seed", "data")
	shared := []string{
		"modules.json",
		"currencies.json",
		"unit_of_measures.json",
		"cash_transaction_reasons.json",
		"role_templates.json",
		"task_templates.json",
		"auth/roles.json",
		"platform/industry_packs.json",
	}
	for _, rel := range shared {
		dev, err := os.ReadFile(filepath.Join(dir, DefaultSeedProfile, rel))
		if err != nil {
			t.Fatalf("read development %s: %v", rel, err)
		}
		prod, err := os.ReadFile(filepath.Join(dir, ProductionSeedProfile, rel))
		if err != nil {
			t.Fatalf("read production %s: %v", rel, err)
		}
		if string(dev) != string(prod) {
			t.Fatalf("production/%s drifted from development catalog copy", rel)
		}
	}
}

func TestUnitOfMeasureCatalogConversionsHaveBaseUnits(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "db", "seed", "data")
	for _, profile := range []string{DefaultSeedProfile, ProductionSeedProfile} {
		t.Run(profile, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, profile, "unit_of_measures.json"))
			if err != nil {
				t.Fatal(err)
			}
			var rows []struct {
				ID               string  `json:"id"`
				Code             string  `json:"code"`
				Name             string  `json:"name"`
				Type             string  `json:"uom_type"`
				IsBaseUnit       bool    `json:"is_base_unit"`
				BaseUnitID       *string `json:"base_unit_id"`
				BaseUnitName     *string `json:"base_unit_name"`
				ConversionFactor float64 `json:"conversion_factor"`
			}
			if err := json.Unmarshal(raw, &rows); err != nil {
				t.Fatal(err)
			}
			if len(rows) == 0 {
				t.Fatal("unit of measure catalog is empty")
			}
			byID := make(map[string]int, len(rows))
			for i, row := range rows {
				if row.ID == "" || row.Code == "" || row.Name == "" {
					t.Fatalf("unit %d has missing identity", i)
				}
				if _, exists := byID[row.ID]; exists {
					t.Fatalf("duplicate unit id %s", row.ID)
				}
				byID[row.ID] = i
			}
			for _, row := range rows {
				if row.ConversionFactor <= 0 {
					t.Errorf("%s has nonpositive conversion factor", row.Code)
				}
				if row.IsBaseUnit {
					if row.BaseUnitID != nil || row.ConversionFactor != 1 {
						t.Errorf("%s has invalid base unit conversion", row.Code)
					}
					continue
				}
				if row.BaseUnitID == nil || row.BaseUnitName == nil {
					t.Errorf("%s has no base unit link", row.Code)
					continue
				}
				baseIndex, exists := byID[*row.BaseUnitID]
				if !exists {
					t.Errorf("%s references missing base unit %s", row.Code, *row.BaseUnitID)
					continue
				}
				base := rows[baseIndex]
				if !base.IsBaseUnit || base.Type != row.Type || base.Name != *row.BaseUnitName {
					t.Errorf("%s has invalid base unit %s", row.Code, base.Code)
				}
			}
		})
	}
}

// The production profile runs against a database with no tenants, so no row may be
// tenant- or company-scoped (a demo row there fails its foreign key on a fresh install).
func TestProductionSeedHasNoTenantScopedRows(t *testing.T) {
	root := filepath.Join("..", "..", "..", "db", "seed", "data", ProductionSeedProfile)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var rows []map[string]any
		if json.Unmarshal(data, &rows) != nil {
			//nolint:nilerr // intentional fallback/not-found return
			return nil
		}
		for _, row := range rows {
			for _, key := range []string{"tenant_id", "company_id"} {
				if v, ok := row[key]; ok && v != nil && v != "" {
					t.Errorf("%s: row %v has %s=%v", path, row["id"], key, v)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSeedSteps_ProductionHasNoStubs(t *testing.T) {
	dev := SeedSteps(DefaultSeedProfile)
	prod := SeedSteps(ProductionSeedProfile)
	if len(prod) == 0 {
		t.Fatal("expected production seed steps")
	}
	if len(prod) >= len(dev) {
		t.Fatalf("production steps (%d) should be a subset of development (%d)", len(prod), len(dev))
	}
	for _, step := range prod {
		if strings.HasPrefix(step.FileName, "stub/") && step.Name != "code_revisions" {
			t.Fatalf("production seed includes stub step %q", step.FileName)
		}
	}
	if stubs := StubSeedSteps(ProductionSeedProfile); len(stubs) != 0 {
		t.Fatalf("production must not include stub steps, got %d", len(stubs))
	}
}

// Shared tenant bundles are upserted by the development profile and only
// inserted by every other one.
func TestDiscoverSeedLayout_SharedTenantsAreInsertOnlyOutsideDevelopment(t *testing.T) {
	root := isolatedSeedDir(t)
	for _, dir := range []string{
		filepath.Join(root, DefaultSeedProfile, "tenants", "DEMO"),
		filepath.Join(root, SharedTenantsDir, "REAL", "companies", "SHOP"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for profile, wantShared := range map[string]bool{DefaultSeedProfile: false, ProductionSeedProfile: true} {
		layout, err := discoverSeedLayout(root, profile)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, scope := range layout.scopes {
			got[scope.label] = scope.insertOnly
		}
		if wantShared != got["tenants/REAL"] || wantShared != got["tenants/REAL/companies/SHOP"] {
			t.Errorf("%s: shared scopes insert-only = %v, want %v", profile, got, wantShared)
		}
		if profile == DefaultSeedProfile && got["tenants/DEMO"] {
			t.Errorf("%s: the profile's own tenant is insert-only", profile)
		}
	}
}

func TestLoadMergedRecords_TagsInsertOnlyRows(t *testing.T) {
	root := isolatedSeedDir(t)
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("production/modules.json", `[{"id":"m1"}]`)
	write("tenants/REAL/companies/SHOP/catalog/products.json", `[{"id":"p1"}]`)
	records, err := loadMergedRecords(root, ProductionSeedProfile, "modules.json", true, nil)
	if err != nil || len(records) != 1 || isInsertOnlyRecord(records[0]) {
		t.Fatalf("profile catalog rows = %v, %v; want one upserted row", records, err)
	}
	records, err = loadMergedRecords(root, ProductionSeedProfile, "catalog/products.json", true, nil)
	if err != nil || len(records) != 1 || !isInsertOnlyRecord(records[0]) {
		t.Fatalf("shared tenant rows = %v, %v; want one insert-only row", records, err)
	}
	records, err = loadMergedRecords(root, DefaultSeedProfile, "catalog/products.json", true, nil)
	if err != nil || len(records) != 1 || isInsertOnlyRecord(records[0]) {
		t.Fatalf("development shared tenant rows = %v, %v; want one upserted row", records, err)
	}
}

func TestSeedSteps_ReferenceParentsPrecedeDependents(t *testing.T) {
	requireLinearBitsSeedBundle(t, DefaultSeedProfile)
	positions := make(map[string]int)
	for index, step := range SeedSteps(DefaultSeedProfile) {
		positions[step.Name] = index
	}
	for _, pair := range [][2]string{
		{"employees", "code_revisions"},
		{"code_revisions", "decision_tables"},
		{"sales_orders", "invoices"},
		{"goods_receipts", "invoices"},
		{"rfqs", "vendor_quotations"},
	} {
		parent, parentFound := positions[pair[0]]
		child, childFound := positions[pair[1]]
		if !parentFound || !childFound || parent >= child {
			t.Fatalf("seed parent %q must precede %q", pair[0], pair[1])
		}
	}
}

func TestResolveUsersJSONPath_Missing(t *testing.T) {
	td := isolatedSeedDir(t)
	_, err := ResolveUsersJSONPath(td, "development")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSecretsRequired_Production(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("SEED_PROFILE", "development")
	if !SecretsRequired() {
		t.Fatal("expected SecretsRequired for APP_ENV=production")
	}
}

func TestSecretsRequired_Staging(t *testing.T) {
	for _, env := range []string{"staging", "stage"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv("APP_ENV", env)
			t.Setenv("SEED_PROFILE", "development")
			if !SecretsRequired() {
				t.Fatalf("expected SecretsRequired for APP_ENV=%s", env)
			}
		})
	}
}

func TestSecretsRequired_DevelopmentLaptop(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("SEED_PROFILE", "development")
	if SecretsRequired() {
		t.Fatal("did not expect SecretsRequired for development profile with development app env")
	}
}

func TestSecretsRequired_SeedProfileProductionIgnored(t *testing.T) {
	// Development-only focus: SEED_PROFILE=production is not a secrets trigger.
	t.Setenv("APP_ENV", "development")
	t.Setenv("SEED_PROFILE", "production")
	if SecretsRequired() {
		t.Fatal("SEED_PROFILE alone must not require deploy-grade secrets")
	}
}

func TestResolveDevSeedUserPassword_UsesDevOverride(t *testing.T) {
	t.Setenv("SEED_DEV_USER_PASSWORD", "dev-override")
	if got := ResolveDevSeedUserPassword(); got != "dev-override" {
		t.Fatalf("expected dev override, got %q", got)
	}
}

func TestResolveDevSeedUserPassword_EmptyWhenUnset(t *testing.T) {
	t.Setenv("SEED_DEV_USER_PASSWORD", "")
	if got := ResolveDevSeedUserPassword(); got != "" {
		t.Fatalf("expected empty override, got %q", got)
	}
}
