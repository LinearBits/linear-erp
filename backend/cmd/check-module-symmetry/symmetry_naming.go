package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// checkPortNaming flags *_port.go files that are unnecessarily
// prefixed with the module name (e.g. system_lookup_port.go in module system).
// The canonical convention is lookup_port.go, not <module>_lookup_port.go.
// Exception tier modules and plugin_port.go are excluded.
func checkPortNaming(module, modPath, tier string) []violation {
	if tier == "exception" {
		return nil
	}
	entries, err := os.ReadDir(modPath)
	if err != nil {
		return nil
	}
	prefix := module + "_"
	var out []violation
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_port.go") {
			continue
		}
		if e.Name() == "plugin_port.go" {
			continue
		}
		if strings.HasPrefix(e.Name(), prefix) {
			out = append(out, violation{
				Module: module,
				Rule:   "naming.port_prefix",
				Detail: fmt.Sprintf("%s has redundant module prefix; rename to %s", e.Name(), strings.TrimPrefix(e.Name(), prefix)),
			})
		}
	}
	return out
}

// checkFunctionsPlacement flags a functions.go at the module root for
// promoted-entity and pure-entity tier modules. functions.go belongs in
// service/ for those tiers; root-level functions.go is a core-tier pattern.
func checkFunctionsPlacement(module, modPath, tier string) []violation {
	if tier != "promoted-entity" && tier != "pure-entity" {
		return nil
	}
	if fileExists(filepath.Join(modPath, "functions.go")) {
		return []violation{{
			Module: module,
			Rule:   "tier.functions_placement",
			Detail: fmt.Sprintf("functions.go at module root is a core-tier pattern; move to service/functions.go for %s tier", tier),
		}}
	}
	return nil
}
