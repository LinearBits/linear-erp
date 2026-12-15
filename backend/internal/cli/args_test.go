package cli

import (
	"os"
	"strings"
	"testing"
)

func TestHasArg(t *testing.T) {
	orig := os.Args
	t.Cleanup(func() { os.Args = orig })

	os.Args = []string{"cmd", "--dry-run", "--steps", "2"}
	if !HasArg("--dry-run") {
		t.Fatal("expected --dry-run")
	}
	if HasArg("--rollback") {
		t.Fatal("did not expect --rollback")
	}

	os.Args = []string{"cmd", "--rollback", "--dry-run"}
	if !HasArg("--rollback") || !HasArg("--dry-run") {
		t.Fatal("expected both flags")
	}
	if HasArg("--dry-run=true") {
		t.Fatal("equals form is not a bare flag")
	}
}

func TestCheckArgs(t *testing.T) {
	orig := os.Args
	t.Cleanup(func() { os.Args = orig })
	flags, valueFlags := []string{"--dry-run", "--rollback"}, []string{"--steps"}
	for _, ok := range [][]string{
		{"cmd"},
		{"cmd", "--dry-run"},
		{"cmd", "--rollback", "--steps", "2"},
		{"cmd", "--steps=2", "--rollback"},
	} {
		os.Args = ok
		if err := CheckArgs(flags, valueFlags); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][]string{
		{"cmd", "--dryrun"},
		{"cmd", "--rolback", "--steps", "2"},
		{"cmd", "--dry-run=true"},
		{"cmd", "--rollback", "2"},
		{"cmd", "--stepsx=2"},
		{"cmd", ""},
	} {
		os.Args = bad
		if err := CheckArgs(flags, valueFlags); err == nil {
			t.Errorf("%v: accepted", bad)
		}
	}
}

func TestHasValueArg(t *testing.T) {
	orig := os.Args
	t.Cleanup(func() { os.Args = orig })
	for args, want := range map[string]bool{"--steps 0": true, "--steps=0": true, "--rollback": false, "--stepsx=1": false} {
		os.Args = append([]string{"cmd"}, strings.Fields(args)...)
		if got := HasValueArg("--steps"); got != want {
			t.Errorf("%q: HasValueArg = %v, want %v", args, got, want)
		}
	}
}
