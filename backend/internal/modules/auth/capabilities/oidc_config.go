package capabilities

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TenantOIDCConfigLoader loads a tenant's OIDC settings (the system module).
type TenantOIDCConfigLoader interface {
	LoadTenantOIDCForTenantID(ctx context.Context, tenantID string) (*plugincaps.TenantOIDCRuntimeConfig, error)
}

type oidcConfigPort struct {
	loader TenantOIDCConfigLoader
}

// NewOIDCConfigPort returns the tenant OIDC settings port. loader is nil when
// the system module is not installed; the port then reports no tenant config.
func NewOIDCConfigPort(loader TenantOIDCConfigLoader) plugincaps.OIDCConfigPort {
	return &oidcConfigPort{loader: loader}
}

func (p *oidcConfigPort) GetTenantOIDCConfig(ctx context.Context, tenantID string) (*plugincaps.TenantOIDCRuntimeConfig, error) {
	if p.loader == nil || strings.TrimSpace(tenantID) == "" {
		return nil, nil
	}
	return p.loader.LoadTenantOIDCForTenantID(ctx, tenantID)
}

var _ plugincaps.OIDCConfigPort = (*oidcConfigPort)(nil)
