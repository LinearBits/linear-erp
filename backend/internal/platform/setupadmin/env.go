// Package setupadmin gates the first-run RPC that makes the caller a tenant admin.
package setupadmin

import (
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// Enabled reports whether setup-admin RPCs may run: ALLOW_SETUP_ADMIN=true in a
// development or test environment. Config refuses ALLOW_SETUP_ADMIN in staging
// and production.
func Enabled() bool {
	return strings.TrimSpace(os.Getenv("ALLOW_SETUP_ADMIN")) == "true" && config.ProcessEnv().IsLocal()
}
