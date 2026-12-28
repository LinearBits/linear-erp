package seed

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type stubTableEntry struct {
	Domain string `json:"domain"`
	Table  string `json:"table"`
}

func stubSeedStep(domain, table string) SeedStep {
	fname := fmt.Sprintf("stub/%s/%s.json", domain, table)
	return SeedStep{Name: table, FileName: fname, TableName: table}
}

// StubSeedSteps returns seed steps for bulk plugin stub entity tables.
// Order comes from logic-workflow-stub-manifest.json; any stub/*.json files found on disk
// but missing from the manifest are appended in sorted path order.
// profile selects the seed data subfolder (development).
func StubSeedSteps(profile string) []SeedStep {
	if strings.TrimSpace(profile) == "" {
		profile = DefaultSeedProfile
	}
	if !isDemoSeedProfile(profile) {
		return nil
	}
	root, err := AutoDetectSeedDataDir(profile)
	if err != nil {
		return nil
	}
	steps, err := buildStubSeedSteps(root, profile)
	if err != nil {
		return nil
	}
	return steps
}

func buildStubSeedSteps(seedDataDir, profile string) ([]SeedStep, error) {
	manifestSteps, err := stubStepsFromManifest(seedDataDir)
	if err != nil {
		return nil, err
	}
	discovered, err := discoverStubSeedSteps(seedDataDir, profile)
	if err != nil {
		return nil, err
	}
	if len(manifestSteps) == 0 {
		return sortStubSeedSteps(discovered), nil
	}
	seen := make(map[string]bool, len(manifestSteps))
	for _, step := range manifestSteps {
		seen[step.FileName] = true
	}
	out := append([]SeedStep{}, manifestSteps...)
	var extras []SeedStep
	for fname, step := range discovered {
		if seen[fname] {
			continue
		}
		extras = append(extras, step)
	}
	sort.Slice(extras, func(i, j int) bool { return extras[i].FileName < extras[j].FileName })
	return append(out, extras...), nil
}

func stubStepsFromManifest(seedDataDir string) ([]SeedStep, error) {
	path := findManifestJSON(seedDataDir)
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- dev seed manifest path
	if err != nil {
		return nil, fmt.Errorf("read stub manifest %s: %w", path, err)
	}
	var manifest struct {
		StubTables []stubTableEntry `json:"stub_tables"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("parse stub manifest %s: %w", path, err)
	}
	seen := make(map[string]bool, len(manifest.StubTables))
	steps := make([]SeedStep, 0, len(manifest.StubTables))
	for _, entry := range manifest.StubTables {
		if entry.Domain == "" || entry.Table == "" || seen[entry.Table] {
			continue
		}
		seen[entry.Table] = true
		steps = append(steps, stubSeedStep(entry.Domain, entry.Table))
	}
	return steps, nil
}

// discoverStubSeedSteps scans nested stub/ directories under common, tenant, and company scopes.
// Keys are relative filenames like stub/api/api_endpoints.json.
func discoverStubSeedSteps(seedDataDir, profile string) (map[string]SeedStep, error) {
	layout, err := discoverSeedLayout(seedDataDir, profile)
	if err != nil {
		return nil, err
	}
	out := make(map[string]SeedStep)
	addStubRoot := func(stubRoot string) error {
		//nolint:gosec // G703: local seed stub directory check.
		info, err := os.Stat(stubRoot)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !info.IsDir() {
			return nil
		}
		//nolint:gosec // G703: local seed stub directory walk.
		return filepath.WalkDir(stubRoot, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
				return nil
			}
			rel, err := filepath.Rel(stubRoot, path)
			if err != nil {
				return err
			}
			fname := filepath.ToSlash(filepath.Join("stub", rel))
			table := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			out[fname] = SeedStep{Name: table, FileName: fname, TableName: table}
			return nil
		})
	}

	if err := addStubRoot(filepath.Join(seedDataDir, profile, "stub")); err != nil {
		return nil, err
	}
	if rawProfile := filepath.Join(seedDataDir, profile); rawProfile != layout.profile.path {
		if err := addStubRoot(filepath.Join(layout.profile.path, "stub")); err != nil {
			return nil, err
		}
	}
	for _, scope := range layout.scopes {
		if err := addStubRoot(filepath.Join(scope.path, "stub")); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func sortStubSeedSteps(steps map[string]SeedStep) []SeedStep {
	out := make([]SeedStep, 0, len(steps))
	for _, step := range steps {
		out = append(out, step)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FileName < out[j].FileName })
	return out
}
