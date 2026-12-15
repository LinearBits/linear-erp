package cli

import (
	"fmt"
	"os"
	"strings"
)

// HasArg reports whether flag is present as its own argument after the program name.
func HasArg(flag string) bool {
	for _, arg := range os.Args[1:] {
		if arg == flag {
			return true
		}
	}
	return false
}

// HasValueArg reports whether a flag that takes a value was given, as
// "--flag value" or "--flag=value".
func HasValueArg(flag string) bool {
	for _, arg := range os.Args[1:] {
		if arg == flag || strings.HasPrefix(arg, flag+"=") {
			return true
		}
	}
	return false
}

// CheckArgs refuses a command line that holds an argument the command does not
// know: flags are the bare arguments it takes, valueFlags the ones followed by
// a value ("--flag value" or "--flag=value"). A command that ignored a
// mistyped flag would run without it: "--dryrun" for "--dry-run" runs for real.
func CheckArgs(flags, valueFlags []string) error {
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		known := false
		for _, f := range flags {
			known = known || arg == f
		}
		for _, f := range valueFlags {
			if arg == f {
				known = true
				i++ // its value
			}
			known = known || strings.HasPrefix(arg, f+"=")
		}
		if !known {
			return fmt.Errorf("unknown argument %q", arg)
		}
	}
	return nil
}
