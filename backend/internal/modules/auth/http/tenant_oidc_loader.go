package authhttp

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TenantOIDCLoader resolves per-tenant OIDC configuration for login.
type TenantOIDCLoader interface {
	LoadTenantOIDCForHost(ctx context.Context, workspaceHost string) (*plugincaps.TenantOIDCRuntimeConfig, error)
}
