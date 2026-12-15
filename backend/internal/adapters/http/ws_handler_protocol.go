package http

import (
	"strings"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func parseSecWebSocketProtocols(header string) []string {
	if header == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(header, ",") {
		p = strings.TrimSpace(strings.Trim(p, `"`))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func extractTokenFromWSProtocols(header string) string {
	return platformhttp.CredentialFromProtocols(header)
}

func negotiateWSSubprotocol(header string) string {
	for _, p := range parseSecWebSocketProtocols(header) {
		if p == WsAppSubprotocol {
			return p
		}
	}
	return ""
}

func canInjectWSTenantScope(role string) bool {
	return tenant.IsPlatformAdminRole(role) ||
		strings.EqualFold(strings.TrimSpace(role), "setup_admin")
}
