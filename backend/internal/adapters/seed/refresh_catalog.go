package seed

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// refreshTableFor maps a scope-relative seed file to the table it seeds.
func refreshTableFor(scopeRel string, steps map[string]string) string {
	switch scopeRel {
	case "auth/users.json", "platform/users.json":
		return "workspace_members"
	case "auth/user_roles.json", "platform/user_roles.json":
		return "user_roles"
	}
	if strings.HasPrefix(scopeRel, "stub/") {
		return strings.TrimSuffix(filepath.Base(scopeRel), ".json")
	}
	return steps[scopeRel]
}

// refreshScopeRel is a profile file's path relative to its tenant or company
// scope (unchanged for a profile-level file).
func refreshScopeRel(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) > 2 && parts[0] == "tenants" {
		parts = parts[2:]
		if len(parts) > 2 && parts[0] == "companies" {
			parts = parts[2:]
		}
	}
	return strings.Join(parts, "/")
}

// refreshCatalog is what every profile loads besides the shared bundles: its
// catalog and its own tenant scopes (such as development-only accounts), as
// row keys per scope-relative file and per table, and module ids by code.
type refreshCatalog struct {
	keys    map[string]map[string]bool
	held    refreshHeld
	modules map[string]string
}

func loadRefreshCatalog(dataRoot string, steps map[string]string) (refreshCatalog, error) {
	cat := refreshCatalog{
		keys:    map[string]map[string]bool{},
		held:    refreshHeld{keys: map[string]bool{}, byTable: map[string]map[string]bool{}},
		modules: map[string]string{},
	}
	profiles, err := ListProfiles(dataRoot)
	if err != nil {
		return cat, err
	}
	for _, profile := range profiles {
		dir := filepath.Join(dataRoot, profile)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
				return err
			}
			rel, _ := filepath.Rel(dir, path)
			scopeRel := refreshScopeRel(filepath.ToSlash(rel))
			table := refreshTableFor(scopeRel, steps)
			var rows []map[string]any
			//nolint:gosec // G122: local seed catalog walk.
			data, err := os.ReadFile(path) // #nosec G304 -- walked seed catalog file
			if err != nil {
				return err
			}
			//nolint:nilerr // intentional fallback/not-found return
			if json.Unmarshal(data, &rows) != nil {
				return nil
			}
			for _, row := range rows {
				id := strVal(row["id"])
				if id == "" {
					id = strVal(row["gift_card_id"])
				}
				if id == "" {
					continue
				}
				if cat.keys[scopeRel] == nil {
					cat.keys[scopeRel] = map[string]bool{}
				}
				cat.keys[scopeRel][id] = true
				cat.held.add(table, id)
				if scopeRel == "modules.json" {
					code, _ := row["code"].(string)
					if prior, ok := cat.modules[code]; ok && prior != id {
						return fmt.Errorf("module %q has id %s in one profile and %s in another", code, prior, id)
					}
					cat.modules[code] = id
				}
			}
			return nil
		})
		if err != nil {
			return cat, fmt.Errorf("read %s catalog: %w", profile, err)
		}
	}
	return cat, nil
}

func readRefreshRows(path string) ([]map[string]any, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- bundle file
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return rows, nil
}

// refreshEmailDomainsFile lists, one per line, the reviewed email domains a
// shared bundle's accounts may use.
const refreshEmailDomainsFile = "auth/email-domains.txt"

// readBundleEmailDomains reads a bundle's reviewed email domains; ok is false
// when the bundle has no list.
func readBundleEmailDomains(bundleDir string) (domains map[string]bool, ok bool, err error) {
	data, err := os.ReadFile(filepath.Join(bundleDir, filepath.FromSlash(refreshEmailDomainsFile))) // #nosec G304 -- bundle file
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	domains = map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		if line != "" && !strings.HasPrefix(line, "#") {
			domains[line] = true
		}
	}
	return domains, true, nil
}

var fixtureEmailLocal = regexp.MustCompile(`(?i)^(test|qa|demo|fixture|dummy|sample)([._+-]|$)`)

// isFixtureEmail is a test, QA or demo account, or one on a reserved or fake domain.
func isFixtureEmail(email string) bool {
	local, domain, ok := strings.Cut(normalizeEmail(email), "@")
	if !ok || fixtureEmailLocal.MatchString(local) {
		return true
	}
	switch domain {
	case "example.com", "example.org", "example.net", "localhost":
		return true
	}
	for _, suffix := range []string{".test", ".example", ".invalid", ".localhost", ".local"} {
		if strings.HasSuffix(domain, suffix) {
			return true
		}
	}
	return false
}

// isBundleAccountEmail is an address a shared bundle may carry: not a
// fixture, and on a reviewed domain when the bundle lists them.
func isBundleAccountEmail(email string, domains map[string]bool, listed bool) bool {
	if isFixtureEmail(email) {
		return false
	}
	_, domain, _ := strings.Cut(normalizeEmail(email), "@")
	return !listed || domains[domain]
}

// validateRefreshedBundle runs every profile's seed validation on a copy of
// the seed tree holding the refreshed files.
func validateRefreshedBundle(bundleDir string, outputs map[string][]byte) error {
	dataRoot := filepath.Dir(filepath.Dir(bundleDir))
	seedRoot := filepath.Dir(dataRoot)
	tmp, err := os.MkdirTemp("", "seed-refresh-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	err = filepath.WalkDir(seedRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(seedRoot, path)
		dst := filepath.Join(tmp, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o750)
		}
		//nolint:gosec // G122: local seed tree walk.
		data, err := os.ReadFile(path) // #nosec G304 -- walked seed tree
		if err != nil {
			return err
		}
		//nolint:gosec // G703: local seed catalog sync destination.
		return os.WriteFile(dst, data, 0o600)
	})
	if err != nil {
		return fmt.Errorf("refresh: copy the seed tree: %w", err)
	}
	bundleRel, _ := filepath.Rel(seedRoot, bundleDir)
	for rel, data := range outputs {
		if err := os.WriteFile(filepath.Join(tmp, bundleRel, filepath.FromSlash(rel)), data, 0o600); err != nil {
			return err
		}
	}
	tmpData := filepath.Join(tmp, filepath.Base(dataRoot))
	profiles, err := ListProfiles(tmpData)
	if err != nil {
		return err
	}
	for _, profile := range profiles {
		if err := ValidateSeedFiles(tmpData, profile); err != nil {
			return fmt.Errorf("refresh refused: the %s profile would not validate: %w", profile, err)
		}
	}
	return nil
}

func refreshKeysOverlap(doc *refreshDoc, source []map[string]any, key string) bool {
	keys := map[string]bool{}
	for _, row := range doc.rows {
		keys[refreshKeyString(row.values[key])] = true
	}
	for _, row := range source {
		if keys[refreshKeyString(row[key])] {
			return true
		}
	}
	return false
}
