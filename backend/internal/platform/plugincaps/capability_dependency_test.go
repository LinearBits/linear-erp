package plugincaps

import (
	"os/exec"
	"strings"
	"testing"
)

func TestPlugincapsDoesNotImportInternalModules(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "github.com/LinearBits/linear-erp/internal/platform/plugincaps").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for _, dep := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		dep = strings.TrimSpace(dep)
		if dep == "" {
			continue
		}
		if strings.Contains(dep, "github.com/LinearBits/linear-erp/internal/modules/") {
			t.Fatalf("plugincaps must not import internal/modules packages, found %q", dep)
		}
	}
}
