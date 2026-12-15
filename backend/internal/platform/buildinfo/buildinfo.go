package buildinfo

import (
	"os"
	"runtime"
	"strings"
)

// Populated via -ldflags at build time:
//
//	go build -ldflags="-X github.com/LinearBits/linear-erp/internal/platform/buildinfo.Version=v1.0.0
//	  -X github.com/LinearBits/linear-erp/internal/platform/buildinfo.Commit=abc1234
//	  -X github.com/LinearBits/linear-erp/internal/platform/buildinfo.BuildTime=2025-01-01T00:00:00Z"
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time"`
	GoVersion string `json:"go_version"`
}

func Get() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		BuildTime: BuildTime,
		GoVersion: runtime.Version(),
	}
}

// CommitSHA resolves the deployed revision consistently across local builds and Railway.
// An empty result means no trustworthy release identifier is available.
func CommitSHA() string {
	for _, candidate := range []string{
		os.Getenv("RAILWAY_GIT_COMMIT_SHA"),
		os.Getenv("BUILD_SHA"),
		Commit,
	} {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" && candidate != "unknown" {
			return candidate
		}
	}
	return ""
}
