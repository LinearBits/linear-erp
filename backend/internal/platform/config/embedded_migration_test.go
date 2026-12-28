package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LinearBits/linear-bits/shared/migrate"
)

func TestComposeMigrationTree(t *testing.T) {
	t.Parallel()

	assertHasBaseAndERP := func(t *testing.T, label, dir string) {
		t.Helper()
		versions, err := migrate.Tree(ComposeMigrationTree(dir)).Versions()
		if err != nil {
			t.Fatalf("%s: Versions() error: %v", label, err)
		}
		if !slices.Contains(versions, "base/001_extensions_and_ledger") {
			t.Errorf("%s: missing base/001_extensions_and_ledger in %v", label, versions)
		}
		if !slices.Contains(versions, migrate.ERPBaselineVersion) {
			t.Errorf("%s: missing %s in %v", label, migrate.ERPBaselineVersion, versions)
		}
	}

	assertHasBaseAndERP(t, "empty dir (embedded base+erp)", "")

	baseOnlyDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(baseOnlyDir, "base"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseOnlyDir, "base", "001_extensions_and_ledger.sql"), []byte("SELECT 1;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertHasBaseAndERP(t, "base-only dir", baseOnlyDir)

	if dir := FindMigrationsDir(""); dir != "" {
		assertHasBaseAndERP(t, "FindMigrationsDir(erp-only)", dir)
	}

	if _, err := ComposeMigrationTreeE(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Fatal("expected ComposeMigrationTreeE to fail on nonexistent explicit directory")
	}
}
