package service

import (
	"os"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// TestMain wires a real RBAC-backed AuthorizationPort into this package's
// permission checks (see permissions.go), which the composition root
// otherwise injects, so tests exercise real allow/deny decisions.
func TestMain(m *testing.M) {
	SetAuthorizationPort(authztest.RealAuthorizationPort())
	os.Exit(m.Run())
}
