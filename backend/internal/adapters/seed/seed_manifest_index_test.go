package seed

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSeedManifestIndexPathsExist(t *testing.T) {
	root, err := AutoDetectSeedDataDir(DefaultSeedProfile)
	if err != nil {
		t.Skip("seed data dir not found:", err)
	}
	seedRoot := filepath.Clean(filepath.Join(root, ".."))
	repoRoot := filepath.Clean(filepath.Join(seedRoot, "..", ".."))

	indexPath := filepath.Join(seedRoot, "seed-manifest-index.json")
	raw, err := os.ReadFile(indexPath) // #nosec G304
	if err != nil {
		t.Fatalf("read seed-manifest-index.json: %v", err)
	}
	var index struct {
		Manifests []struct {
			YAML string `json:"yaml"`
			JSON string `json:"json"`
		} `json:"manifests"`
		AuxiliaryFiles []struct {
			Path string `json:"path"`
		} `json:"auxiliary_files"`
	}
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatalf("parse index: %v", err)
	}
	for _, m := range index.Manifests {
		for _, rel := range []string{m.YAML, m.JSON} {
			if rel == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(repoRoot, rel)); err != nil {
				t.Errorf("manifest path missing: %s (%v)", rel, err)
			}
		}
	}
	for _, aux := range index.AuxiliaryFiles {
		if _, err := os.Stat(filepath.Join(repoRoot, aux.Path)); err != nil {
			t.Errorf("auxiliary path missing: %s (%v)", aux.Path, err)
		}
	}
}
