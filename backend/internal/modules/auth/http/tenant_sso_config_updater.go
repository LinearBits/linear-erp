package authhttp

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/tenantsettings"
)

// TenantSSOConfigUpdater persists per-tenant OIDC settings.
type TenantSSOConfigUpdater interface {
	UpdateTenantSsoConfig(ctx context.Context, req tenantsettings.UpdateTenantSsoConfigRequest) (*tenantsettings.TenantSsoConfigResponse, error)
}
