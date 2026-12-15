package seed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateDecisionTableLogicKeys_DevProfile(t *testing.T) {
	root := seedDataRoot(t)
	if err := validateDecisionTableLogicKeys(root, "development"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateWorkflowLogicKeys_DevProfile(t *testing.T) {
	root := seedDataRoot(t)
	if err := validateWorkflowLogicKeys(root, "development"); err != nil {
		t.Fatal(err)
	}
}

func seedDataRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		for _, sub := range []string{"db/seed/data", filepath.Join("backend", "db", "seed", "data")} {
			checkDir := filepath.Join(dir, sub)
			if _, err := os.Stat(checkDir); err == nil {
				return checkDir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatal("db/seed/data not found")
	return ""
}
