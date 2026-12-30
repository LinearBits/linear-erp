package seed

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// DefaultSeedProfile is the on-disk subfolder under db/seed/data when SEED_PROFILE is unset
// and APP_ENV is not deploy-grade (see [SecretsRequired]).
const DefaultSeedProfile = "development"

// ProductionSeedProfile is the catalog-only seed tree for staging/production.
const ProductionSeedProfile = "production"

// DefaultDevSeedPassword is no longer compiled into this package. Local seed
// must set SEED_DEV_USER_PASSWORD (see the Makefile seed target).

func dataProfile(profile string) string {
	p := strings.TrimSpace(profile)
	if p == "" {
		return DefaultSeedProfile
	}
	return p
}

// ResolveProfile returns SEED_PROFILE when set. Otherwise deploy-grade environments
// (staging/production, see [SecretsRequired]) get the catalog-only [ProductionSeedProfile]
// — no demo tenants, users or PINs — and every other environment gets [DefaultSeedProfile].
func ResolveProfile() string {
	if p := strings.TrimSpace(os.Getenv("SEED_PROFILE")); p != "" {
		return p
	}
	if SecretsRequired() {
		return ProductionSeedProfile
	}
	return DefaultSeedProfile
}

// CheckProfileAllowed refuses the demo profile (demo tenants, users with the
// built-in password and PIN 1234) in a deploy-grade environment, however it
// was selected.
func CheckProfileAllowed(profile string) error {
	if SecretsRequired() && isDemoSeedProfile(profile) {
		return fmt.Errorf("seed profile %q (demo tenants, users and PINs) cannot be loaded in APP_ENV %q; use %q",
			profile, config.ProcessEnv(), ProductionSeedProfile)
	}
	return nil
}

// isDemoSeedProfile is true for the development demo tree.
func isDemoSeedProfile(profile string) bool {
	return dataProfile(profile) == DefaultSeedProfile
}

// ListProfiles returns seed profile directory names under seedDataDir that contain modules.json.
func ListProfiles(seedDataDir string) ([]string, error) {
	if strings.TrimSpace(seedDataDir) == "" {
		return nil, fmt.Errorf("seed data directory is empty")
	}
	entries, err := os.ReadDir(seedDataDir)
	if err != nil {
		return nil, fmt.Errorf("list seed profiles: %w", err)
	}
	var profiles []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(seedDataDir, e.Name(), "modules.json")); err != nil {
			continue
		}
		profiles = append(profiles, e.Name())
	}
	sort.Strings(profiles)
	return profiles, nil
}

// SecretsRequired is true when seed must not use placeholder or default
// passwords: every environment except development and test.
func SecretsRequired() bool {
	return !config.ProcessEnv().IsLocal()
}

// ResolveSeedDemoPassword returns the seeded default-tenant (“tenant_demo”)
// login password from SEED_DEMO_USER_PASSWORD.
func ResolveSeedDemoPassword() string {
	return strings.TrimSpace(os.Getenv("SEED_DEMO_USER_PASSWORD"))
}

// ResolveDevSeedUserPassword returns the password override applied to every seeded user.
// It is optional in development and required for deploy-grade runs (see SecretsRequired).
// It comes from SEED_DEV_USER_PASSWORD; empty means each users.json row must
// supply its own password.
func ResolveDevSeedUserPassword() string {
	return strings.TrimSpace(os.Getenv("SEED_DEV_USER_PASSWORD"))
}

// ResolveDevEmployeePIN returns the default plaintext PIN for seeded employees.
// The seeder hashes this value before writing employees.pos_pin_hash, which
// VerifyEmployeePIN checks.
// Only the development profile sets a PIN; every other profile seeds employees
// without one. On the development profile:
//  1. SEED_DEV_EMPLOYEE_PIN (explicit override)
//  2. built-in demo default outside deploy-grade environments: 1234
//  3. empty string (employees are seeded without a PIN)
func ResolveDevEmployeePIN() string {
	return resolveEmployeePINForProfile(ResolveProfile())
}

func resolveEmployeePINForProfile(profile string) string {
	if !isDemoSeedProfile(profile) {
		return ""
	}
	if v := strings.TrimSpace(os.Getenv("SEED_DEV_EMPLOYEE_PIN")); v != "" {
		return v
	}
	if !SecretsRequired() {
		return "1234"
	}
	return ""
}

// ResolveUsersJSONPath returns the path to a representative users.json for the active profile.
// It prefers the first tenant directory found under <profile>/tenants/<tenant>/auth/users.json,
// then the shared tenants/<tenant>/auth/users.json.
func ResolveUsersJSONPath(seedDataDir string, profile string) (string, error) {
	if seedDataDir == "" {
		return "", fmt.Errorf("seed data directory is empty")
	}
	prof := dataProfile(profile)
	var roots []string
	for _, r := range seedDataRoots(seedDataDir) {
		roots = append(roots, filepath.Join(r, prof, "tenants"))
	}
	for _, r := range seedDataRoots(seedDataDir) {
		roots = append(roots, filepath.Join(r, SharedTenantsDir))
	}
	for _, tenantsRoot := range roots {
		tenantPaths, _ := readSeedDirectories(tenantsRoot)
		for _, tDir := range tenantPaths {
			p := filepath.Join(tDir, "auth/users.json")
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	platformUsers := filepath.Join(seedDataDir, prof, "platform", "users.json")
	//nolint:gosec // G703: internal seed profile path check.
	if _, err := os.Stat(platformUsers); err == nil {
		return platformUsers, nil
	}
	return "", fmt.Errorf(
		"users seed file not found: tried tenants/*/auth/users.json and %s",
		platformUsers,
	)
}

// AutoDetectSeedDataDir returns SEED_DATA_DIR if set and valid, else finds db/seed/data under cwd
// that contains a resolvable users.json for the given profile.
func AutoDetectSeedDataDir(profile string) (string, error) {
	hasProfile := func(dir string) bool {
		//nolint:gosec // G703: the operator selects the local seed root; this checks its directory metadata.
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return false
		}
		_, err = ResolveUsersJSONPath(dir, profile)
		return err == nil
	}
	if dir := os.Getenv("SEED_DATA_DIR"); dir != "" && hasProfile(dir) {
		return dir, nil
	}
	cwd, _ := os.Getwd()
	for dir := cwd; ; dir = filepath.Dir(dir) {
		candidates := []string{
			filepath.Join(dir, "db", "seed", "data"),
			filepath.Join(dir, "backend", "db", "seed", "data"),
		}
		for _, candidate := range candidates {
			if hasProfile(candidate) {
				return candidate, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return "", fmt.Errorf(
		"SEED_DATA_DIR not set and no users.json found for profile %q (expected %s/users.json or users.json under db/seed/data)",
		profile,
		profile,
	)
}

// LoadMergedJSON reads and concatenates entity records in this order:
// profile root -> <profile>/tenants/* (and their companies) -> shared tenants/* (and their companies).
// If no source file exists, it returns os.ErrNotExist.
func LoadMergedJSON(seedDataDir, profile, filename string) ([]map[string]any, error) {
	return loadMergedRecords(seedDataDir, profile, filename, false, nil)
}

// loadMergedRecords is LoadMergedJSON without the shared bundles in skip;
// tagInsertOnly marks each record read from an insert-only scope with
// seedInsertOnlyKey.
func loadMergedRecords(seedDataDir, profile, filename string, tagInsertOnly bool, skip map[string]bool) ([]map[string]any, error) {
	if seedDataDir == "" {
		var err error
		seedDataDir, err = AutoDetectSeedDataDir(profile)
		if err != nil {
			return nil, err
		}
	}
	layout, err := discoverSeedLayout(seedDataDir, profile)
	if err != nil {
		return nil, err
	}
	layout = layout.skipping(skip)

	var (
		merged    []map[string]any
		loadedAny bool
	)
	for _, src := range layout.entitySources(filename) {
		recs, loaded, err := loadJSONArraySource(seedDataDir, src)
		if err != nil {
			return nil, err
		}
		if loaded {
			if tagInsertOnly && src.InsertOnly {
				for _, rec := range recs {
					rec[seedInsertOnlyKey] = true
				}
			}
			merged = append(merged, recs...)
			loadedAny = true
		}
	}

	if !loadedAny {
		return nil, os.ErrNotExist
	}
	return merged, nil
}
