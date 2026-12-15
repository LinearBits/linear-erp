package seed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildStubSeedSteps_FromManifest(t *testing.T) {
	root := requireLinearBitsSeedBundle(t, DefaultSeedProfile)

	steps, err := buildStubSeedSteps(root, DefaultSeedProfile)
	if err != nil {
		t.Fatalf("buildStubSeedSteps: %v", err)
	}
	if len(steps) < 40 {
		t.Fatalf("expected at least 40 stub steps from manifest, got %d", len(steps))
	}
	if steps[0].FileName != "stub/assets/asset_categories.json" {
		t.Fatalf("expected manifest order to start with asset_categories, got %q", steps[0].FileName)
	}
	if steps[0].TableName != "asset_categories" {
		t.Fatalf("table name %q", steps[0].TableName)
	}
}

func TestDiscoverStubSeedSteps_NestedCompanyFolder(t *testing.T) {
	seedDir := t.TempDir()
	profileDir := filepath.Join(seedDir, "development", "tenants", "DEV", "companies", "ACME")
	stubFile := filepath.Join(profileDir, "stub", "commissions", "commission_rules.json")
	if err := os.MkdirAll(filepath.Dir(stubFile), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(stubFile, []byte(`[{"id":"cr1"}]`), 0o644); err != nil {
		t.Fatalf("write stub file: %v", err)
	}

	found, err := discoverStubSeedSteps(seedDir, "development")
	if err != nil {
		t.Fatalf("discoverStubSeedSteps: %v", err)
	}
	step, ok := found["stub/commissions/commission_rules.json"]
	if !ok {
		t.Fatalf("expected discovered stub path, got keys: %v", found)
	}
	if step.TableName != "commission_rules" {
		t.Fatalf("table name %q", step.TableName)
	}
}

func TestStubSeedSteps_RespectsProfileScope(t *testing.T) {
	seedDir := t.TempDir()
	devTenant := filepath.Join(seedDir, "development", "tenants", "DEV", "companies", "ACME")
	stubFile := filepath.Join(devTenant, "stub", "custom", "custom_plugin_data.json")
	if err := os.MkdirAll(filepath.Dir(stubFile), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(stubFile, []byte(`[{"id":"x1"}]`), 0o644); err != nil {
		t.Fatalf("write stub file: %v", err)
	}

	steps, err := buildStubSeedSteps(seedDir, "development")
	if err != nil {
		t.Fatalf("buildStubSeedSteps: %v", err)
	}
	found := false
	for _, step := range steps {
		if step.FileName == "stub/custom/custom_plugin_data.json" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected development-scoped stub step, got %d steps", len(steps))
	}
}

func TestStubSeedSteps_MatchesManifestWhenNoExtraFiles(t *testing.T) {
	root, err := AutoDetectSeedDataDir(DefaultSeedProfile)
	if err != nil {
		t.Skipf("seed data dir not available: %v", err)
	}
	manifestSteps, err := stubStepsFromManifest(root)
	if err != nil {
		t.Fatalf("stubStepsFromManifest: %v", err)
	}
	steps := StubSeedSteps(DefaultSeedProfile)
	if len(steps) < len(manifestSteps) {
		t.Fatalf("StubSeedSteps len %d < manifest len %d", len(steps), len(manifestSteps))
	}
	for i := range manifestSteps {
		if steps[i] != manifestSteps[i] {
			t.Fatalf("step %d: got %+v want %+v", i, steps[i], manifestSteps[i])
		}
	}
}
