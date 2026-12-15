package config

import (
	"os"
	"strings"
)

// ResolveListenPort returns the TCP port the HTTP server and in-container probes
// should use. We prefer HTTP_PORT over PORT so we can hardcode the port in Railway
// deployments to bypass Railway's dynamic PORT injection.
//
// Precedence: HTTP_PORT (non-empty) → PORT (non-empty) → "8081".
func ResolveListenPort() string {
	if p := strings.TrimSpace(os.Getenv("HTTP_PORT")); p != "" {
		return p
	}
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		return p
	}
	return "8081"
}
