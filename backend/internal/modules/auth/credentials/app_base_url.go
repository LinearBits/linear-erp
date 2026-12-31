package credentials

import (
	"context"
	"log/slog"
	"net/url"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// resolveEmailAppBaseURL picks the origin embedded in outbound auth emails.
// A client-supplied app_url is used only when it is a bare origin matching
// CORS_ORIGINS; otherwise the server-configured APP_BASE_URL is used.
func resolveEmailAppBaseURL(requestedAppURL, serverAppBaseURL string, corsOrigins []string) string {
	fallback := strings.TrimRight(strings.TrimSpace(serverAppBaseURL), "/")
	raw := strings.TrimSpace(requestedAppURL)
	if raw == "" || strings.Contains(raw, "\\") || strings.Contains(raw, "#") {
		return fallback
	}
	requested := strings.TrimRight(raw, "/")
	u, err := url.Parse(requested)
	if err != nil || u.Opaque != "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return fallback
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "https" && scheme != "http") || u.Host == "" {
		return fallback
	}
	origin := scheme + "://" + strings.ToLower(u.Host)
	if platformhttp.IsAllowedCORSOrigin(origin, corsOrigins) {
		return origin
	}
	return fallback
}

// emailBaseURL is the origin a link in an auth email opens on. An account in
// a workspace gets its workspace's own address, wherever the email was asked
// for; an account without one (a new owner before onboarding) gets the
// requesting page's origin when allowed, else APP_BASE_URL.
func (s *Service) emailBaseURL(ctx context.Context, user *types.User, requestedAppURL string) string {
	if user != nil {
		if origin := s.workspaceOrigin(ctx, user.TenantID); origin != "" {
			return origin
		}
	}
	return resolveEmailAppBaseURL(requestedAppURL, s.appBaseURL, s.corsOrigins)
}

func (s *Service) workspaceOrigin(ctx context.Context, tenantID string) string {
	if strings.TrimSpace(tenantID) == "" || s.tenants == nil {
		return ""
	}
	t, err := s.tenants.GetTenant(ctx, tenantID)
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "auth.credentials.workspace_origin_lookup_failed",
				slog.String("tenant_id", tenantID),
				logging.ErrorAttr(err),
			)
		}
		return ""
	}
	if t == nil {
		return ""
	}
	host, _ := t["host"].(string)
	return platformhttp.WorkspaceOrigin(s.appBaseURL, s.appBaseDomain, host)
}
