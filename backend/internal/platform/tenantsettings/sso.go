package tenantsettings

type TenantSsoConfigResponse struct {
	Enabled           bool     `json:"enabled"`
	ProviderLabel     string   `json:"provider_label,omitempty"`
	Issuer            string   `json:"issuer,omitempty"`
	ClientID          string   `json:"client_id,omitempty"`
	HasClientSecret   bool     `json:"has_client_secret"`
	DomainAllowlist   []string `json:"domain_allowlist"`
	SignInRedirectURI string   `json:"sign_in_redirect_uri,omitempty"`
	// TrustProviderEmail lets an IdP that omits email_verified (Entra ID /
	// Azure AD) link existing accounts by email. Off by default.
	TrustProviderEmail bool `json:"trust_provider_email"`
}

type UpdateTenantSsoConfigRequest struct {
	Enabled         *bool    `json:"enabled,omitempty"`
	ProviderLabel   *string  `json:"provider_label,omitempty"`
	Issuer          *string  `json:"issuer,omitempty"`
	ClientID        *string  `json:"client_id,omitempty"`
	ClientSecret    *string  `json:"client_secret,omitempty"`
	DomainAllowlist []string `json:"domain_allowlist,omitempty"`
	// TrustProviderEmail is optional; omitting it keeps the saved setting.
	TrustProviderEmail *bool `json:"trust_provider_email,omitempty"`
}
