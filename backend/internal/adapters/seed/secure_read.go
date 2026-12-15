package seed

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// secureReadFileAt reads a file from an absolute or relative path, ensuring it is within baseDir.
func secureReadFileAt(baseDir, fullPath string) ([]byte, error) {
	if baseDir == "" {
		return nil, fmt.Errorf("base directory not set")
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to get absolute path for base directory: %w", err)
	}

	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get absolute path for target: %w", err)
	}

	baseWithSep := absBase
	if !strings.HasSuffix(baseWithSep, string(filepath.Separator)) {
		baseWithSep += string(filepath.Separator)
	}

	if !strings.HasPrefix(absPath, baseWithSep) && absPath != absBase {
		return nil, fmt.Errorf("path traversal attempt blocked: %s", fullPath)
	}

	return os.ReadFile(absPath)
}
