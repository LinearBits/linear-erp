// Package erproot locates the shared ERP frontend/contracts tree inside
// linear-pad (`packages/erp-shared`) used by backend quality gates.
//
// Callers resolve the root at runtime instead of assuming a fixed relative
// depth (cwd may be backend/erp/, a module subdirectory, or CI workspace).
package erproot

import (
	"os"
	"path/filepath"
	"sync"
)

// EnvVar overrides discovery with an explicit path.
const EnvVar = "ERP_ROOT"

// maxWalkUp bounds the ancestor search so a stray invocation cannot walk to /.
const maxWalkUp = 10

// markerPath identifies the shared ERP frontend tree inside linear-pad.
var markerPath = filepath.Join("packages", "erp-shared", "apps", "tenants", "src")

var (
	once   sync.Once
	cached string
)

// Resolve returns the absolute path to the root holding packages/erp-shared.
// Resolution order: $ERP_ROOT, then a walk up from the working directory.
func Resolve() (string, bool) {
	once.Do(func() { cached = discover() })
	return cached, cached != ""
}

func discover() string {
	if env := os.Getenv(EnvVar); env != "" {
		if abs, err := filepath.Abs(env); err == nil && isERPRoot(abs) {
			return abs
		}
		return ""
	}

	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for i := 0; i < maxWalkUp; i++ {
		if isERPRoot(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func isERPRoot(dir string) bool {
	//nolint:gosec // G703: repository root marker lookup.
	info, err := os.Stat(filepath.Join(dir, markerPath))
	return err == nil && info.IsDir()
}

// Join builds a path inside the resolved root.
func Join(parts ...string) (string, bool) {
	root, ok := Resolve()
	if !ok {
		return "", false
	}
	return filepath.Join(append([]string{root}, parts...)...), true
}
