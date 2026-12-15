package seed

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// jsonArraySource describes one JSON-array file to load in a deterministic merge order.
// Path is absolute on disk; Root confines path-traversal checks to the owning seed tree;
// Label is a user-facing relative identifier used in error messages.
type jsonArraySource struct {
	Root       string
	Path       string
	Label      string
	InsertOnly bool
}

// SharedTenantsDir is the folder under db/seed/data holding tenant bundles
// every profile loads: the development profile upserts them like its own
// files, every other profile imports a bundle once, while its tenant is
// absent, inserting only the rows a database lacks.
const SharedTenantsDir = "tenants"

// privateSeedDataDir resolves an optional private seed data overlay via
// SEED_PRIVATE_DATA_DIR, LINEARBITS_PRIVATE_ROOT, or a sibling private overlay
// checkout. Synthetic temp roots do not inherit sibling directories.
func privateSeedDataDir(seedDataDir string) string {
	if envDir, ok := os.LookupEnv("SEED_PRIVATE_DATA_DIR"); ok {
		trimmed := strings.TrimSpace(envDir)
		if trimmed == "" {
			return ""
		}
		if info, err := os.Stat(trimmed); err == nil && info.IsDir() {
			return trimmed
		}
		return ""
	}
	if privRoot, ok := os.LookupEnv("LINEARBITS_PRIVATE_ROOT"); ok {
		trimmed := strings.TrimSpace(privRoot)
		if trimmed == "" {
			return ""
		}
		candidate := filepath.Join(trimmed, "linear-erp", "backend", "db", "seed", "data")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		return ""
	}
	abs, err := filepath.Abs(seedDataDir)
	if err != nil {
		return ""
	}
	ossSuffix := filepath.Join("linear-erp-oss", "backend", "db", "seed", "data")
	legacySuffix := filepath.Join("linear-erp", "backend", "db", "seed", "data")
	if !strings.HasSuffix(abs, ossSuffix) && !strings.HasSuffix(abs, legacySuffix) {
		return ""
	}
	workspaceRoot := abs
	for range 5 {
		workspaceRoot = filepath.Dir(workspaceRoot)
	}
	candidate := filepath.Join(workspaceRoot, "linear-private", "linear-erp", "backend", "db", "seed", "data")
	if info, err := os.Stat(candidate); err == nil && info.IsDir() && candidate != abs {
		return candidate
	}
	return ""
}

// seedDataRoots returns seedDataDir plus the optional private overlay root when distinct.
func seedDataRoots(seedDataDir string) []string {
	if priv := privateSeedDataDir(seedDataDir); priv != "" {
		return []string{seedDataDir, priv}
	}
	return []string{seedDataDir}
}

// insertOnly marks a shared tenant bundle loaded by a profile that must never
// overwrite rows a live database already holds.
type seedScope struct {
	root       string
	path       string
	label      string
	insertOnly bool
	bundle     string // the shared tenant bundle (its directory name) an insert-only scope belongs to
}

func (s seedScope) source(filename string) jsonArraySource {
	return jsonArraySource{
		Root:       s.root,
		Path:       filepath.Join(s.path, filename),
		Label:      s.label + "/" + filename,
		InsertOnly: s.insertOnly,
	}
}

type seedLayout struct {
	profile seedScope
	scopes  []seedScope
}

func discoverSeedLayout(root, profile string) (seedLayout, error) {
	profile = dataProfile(profile)
	layout := seedLayout{profile: seedScope{root: root, path: filepath.Join(root, profile), label: profile}}
	seenProfileTenants := make(map[string]bool)
	if err := layout.addTenantScopes(root, filepath.Join(layout.profile.path, "tenants"), false, seenProfileTenants); err != nil {
		return seedLayout{}, err
	}
	if priv := privateSeedDataDir(root); priv != "" {
		if err := layout.addTenantScopes(priv, filepath.Join(priv, profile, "tenants"), false, seenProfileTenants); err != nil {
			return seedLayout{}, err
		}
	}
	seenSharedTenants := make(map[string]bool)
	if err := layout.addTenantScopes(root, filepath.Join(root, SharedTenantsDir), !isDemoSeedProfile(profile), seenSharedTenants); err != nil {
		return seedLayout{}, err
	}
	if priv := privateSeedDataDir(root); priv != "" {
		if err := layout.addTenantScopes(priv, filepath.Join(priv, SharedTenantsDir), !isDemoSeedProfile(profile), seenSharedTenants); err != nil {
			return seedLayout{}, err
		}
	}
	return layout, nil
}

func (l *seedLayout) addTenantScopes(scopeRoot, tenantsRoot string, insertOnly bool, seen map[string]bool) error {
	tenantPaths, err := readSeedDirectories(tenantsRoot)
	if err != nil {
		return fmt.Errorf("read tenant seed scopes %s: %w", tenantsRoot, err)
	}
	for _, tenantPath := range tenantPaths {
		name := filepath.Base(tenantPath)
		if seen != nil {
			if seen[name] {
				continue
			}
			seen[name] = true
		}
		tenantLabel := "tenants/" + name
		bundle := ""
		if insertOnly {
			bundle = name
		}
		l.scopes = append(l.scopes, seedScope{root: scopeRoot, path: tenantPath, label: tenantLabel, insertOnly: insertOnly, bundle: bundle})
		companiesRoot := filepath.Join(tenantPath, "companies")
		companyPaths, err := readSeedDirectories(companiesRoot)
		if err != nil {
			return fmt.Errorf("read company seed scopes %s: %w", companiesRoot, err)
		}
		for _, companyPath := range companyPaths {
			l.scopes = append(l.scopes, seedScope{
				root:       scopeRoot,
				path:       companyPath,
				label:      tenantLabel + "/companies/" + filepath.Base(companyPath),
				insertOnly: insertOnly,
				bundle:     bundle,
			})
		}
	}
	return nil
}

// skipping leaves out the scopes of the shared tenant bundles named in skip.
func (l seedLayout) skipping(skip map[string]bool) seedLayout {
	if len(skip) == 0 {
		return l
	}
	scopes := make([]seedScope, 0, len(l.scopes))
	for _, scope := range l.scopes {
		if !skip[scope.bundle] {
			scopes = append(scopes, scope)
		}
	}
	l.scopes = scopes
	return l
}

func readSeedDirectories(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(root, entry.Name()))
		}
	}
	return dirs, nil
}

func (l seedLayout) entitySources(filename string) []jsonArraySource {
	sources := make([]jsonArraySource, 0, 1+len(l.scopes))
	sources = append(sources, l.profile.source(filename))
	for _, scope := range l.scopes {
		sources = append(sources, scope.source(filename))
	}
	return sources
}

func (l seedLayout) authSources(filename string) []jsonArraySource {
	sources := make([]jsonArraySource, 0, 1+len(l.scopes))
	platform := seedScope{root: l.profile.root, path: filepath.Join(l.profile.path, "platform"), label: "platform"}
	sources = append(sources, platform.source(filename))
	for _, scope := range l.scopes {
		sources = append(sources, scope.source("auth/"+filename))
	}
	return sources
}

// seedInsertOnlyKey tags a record loaded from an insert-only scope. Like every
// key starting with "_", it is seed metadata and never reaches a column.
const seedInsertOnlyKey = "_seed_insert_only"

func isInsertOnlyRecord(rec map[string]any) bool {
	v, _ := rec[seedInsertOnlyKey].(bool)
	return v
}

// loadAuthRecords concatenates an auth file (users.json, user_roles.json) from
// the platform scope and every tenant and company scope but the shared
// bundles in skip.
func loadAuthRecords(seedDataDir, profile, filename string, tagInsertOnly bool, skip map[string]bool) ([]map[string]any, error) {
	layout, err := discoverSeedLayout(seedDataDir, profile)
	if err != nil {
		return nil, err
	}
	layout = layout.skipping(skip)
	var all []map[string]any
	for _, src := range layout.authSources(filename) {
		recs, loaded, err := loadJSONArraySource(seedDataDir, src)
		if err != nil {
			return nil, err
		}
		if !loaded {
			continue
		}
		if tagInsertOnly && src.InsertOnly {
			for _, rec := range recs {
				rec[seedInsertOnlyKey] = true
			}
		}
		all = append(all, recs...)
	}
	return all, nil
}

// loadJSONArraySource reads a single JSON-array source and returns:
//   - records
//   - loaded=true when file exists and parsed
//   - loaded=false when file doesn't exist
func loadJSONArraySource(seedDataDir string, src jsonArraySource) ([]map[string]any, bool, error) {
	baseRoot := src.Root
	if baseRoot == "" {
		baseRoot = seedDataDir
	}
	data, err := secureReadFileAt(baseRoot, src.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("%s: read: %w", src.Label, err)
	}
	var recs []map[string]any
	if err := json.Unmarshal(data, &recs); err != nil {
		return nil, false, fmt.Errorf("%s: invalid JSON: %w", src.Label, err)
	}
	return recs, true, nil
}
