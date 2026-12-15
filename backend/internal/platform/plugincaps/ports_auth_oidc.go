package plugincaps

import (
	"context"
)

// CapOIDCConfig is the capability name for per-tenant OIDC runtime configuration.
// The auth module provides this capability; consumers resolve it to obtain the
// TenantOIDCRuntimeConfig needed to build a per-tenant OIDC client at login time.
const CapOIDCConfig = "auth.oidc_config"

// TenantOIDCRuntimeConfig is used by auth login to build a per-tenant OIDC client.
type TenantOIDCRuntimeConfig struct {
	Issuer          string   `json:"issuer"`
	ClientID        string   `json:"client_id"`
	ClientSecret    string   `json:"client_secret"`
	ProviderLabel   string   `json:"provider_label"`
	DomainAllowlist []string `json:"domain_allowlist"`
	// TrustProviderEmail treats the IdP's email as verified when the id_token
	// omits email_verified. An explicit email_verified=false is still refused.
	TrustProviderEmail bool `json:"trust_provider_email"`
}

// OIDCConfigPort resolves per-tenant OIDC runtime configuration without direct
// imports to the auth module's internals.
type OIDCConfigPort interface {
	// GetTenantOIDCConfig returns the OIDC provider config for the given tenant.
	// Returns nil when OIDC is not configured for that tenant.
	GetTenantOIDCConfig(ctx context.Context, tenantID string) (*TenantOIDCRuntimeConfig, error)
}
