package quality

import (
	"os"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/erproot"
)

// erpPathOrSkip resolves a path inside linear-pad's packages/erp-shared tree,
// skipping only if the shared tree is absent in a standalone Go module test.
func erpPathOrSkip(t *testing.T, parts ...string) string {
	t.Helper()
	path, ok := erproot.Join(parts...)
	if !ok {
		t.Skipf("packages/erp-shared not found; set %s to run this gate", erproot.EnvVar)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s in linear-pad checkout: %v", path, err)
	}
	return path
}

// erpReadFileOrSkip reads a file from linear-pad's packages/erp-shared tree,
// skipping when the tree is absent and failing when the file itself is missing.
func erpReadFileOrSkip(t *testing.T, parts ...string) []byte {
	t.Helper()
	raw, err := os.ReadFile(erpPathOrSkip(t, parts...))
	if err != nil {
		t.Fatalf("read %v: %v", parts, err)
	}
	return raw
}
