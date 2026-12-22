package quality

import (
	"sort"
	"strings"
	"testing"
)

// moduleOf names the feature module that owns a package, or "" outside one.
func moduleOf(pkg string) string {
	rest, ok := strings.CutPrefix(pkg, "internal/modules/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// A module reaches another through its plugincaps port. Only the registry
// that lists every module (allimports) imports them directly.
func TestArchitecture_ModulesDoNotImportEachOther(t *testing.T) {
	var violations []string
	for src, targets := range collectERPProdImports(t, erpArchBackendRoot(t)) {
		from := moduleOf(src)
		if from == "" || from == "allimports" {
			continue
		}
		for _, dst := range targets {
			if to := moduleOf(dst); to != "" && to != from {
				violations = append(violations, src+" -> "+dst)
			}
		}
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("use a plugincaps port instead of importing another module:\n%s", strings.Join(violations, "\n"))
	}
}
