package credentials

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// resolveEmailAppBaseURL picks the origin embedded in outbound auth emails.
// A client-supplied app_url is used only when it matches CORS_ORIGINS; otherwise
// the server-configured APP_BASE_URL is used.
func resolveEmailAppBaseURL(requestedAppURL, serverAppBaseURL string, corsOrigins []string) string {
	requested := strings.TrimRight(strings.TrimSpace(requestedAppURL), "/")
	if requested != "" && platformhttp.IsAllowedCORSOrigin(requested, corsOrigins) {
		return requested
	}
	return strings.TrimRight(strings.TrimSpace(serverAppBaseURL), "/")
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
