package main

import (
	"io"
	"os"
	"testing"

	"github.com/LinearBits/linear-erp/internal/cli"
)

// Every argument run() and validate() read is one the command accepts, and a
// mistyped one is refused instead of ignored.
func TestSeedFlags(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

	for _, flag := range []string{
		"validate", "--validate", "validate-all", "--validate-all",
		"--dry-run", "--skip-validate", "--no-backup", "--no-strict", "--post-only",
	} {
		os.Args = []string{"seed", flag}
		if err := cli.CheckArgs(seedFlags, nil); err != nil {
			t.Errorf("%s refused: %v", flag, err)
		}
	}
	for _, bad := range []string{"--dryrun", "--nobackup", "validate_all", "--post-only=1"} {
		os.Args = []string{"seed", bad}
		if err := cli.CheckArgs(seedFlags, nil); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestRefreshRequiresSourceAndBundle(t *testing.T) {
	t.Setenv("SEED_REFRESH_SOURCE_URL", "")
	for _, args := range [][]string{{}, {"--bundle", "db/seed/data/tenants/X"}, {"--source", "postgres://x", "extra"}} {
		if err := refresh(args, io.Discard); err == nil {
			t.Errorf("refresh %v accepted", args)
		}
	}
}
