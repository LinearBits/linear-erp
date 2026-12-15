package app

import (
	"strings"
	"testing"
)

// /bootstrap/context answers every signed-in caller. The tenant rows in it are
// built from a list of columns, so the single sign-on secret and provider
// settings (and any column added later) are not sent unless named.
func TestBootstrapTenantJSONSendsOnlyNamedColumns(t *testing.T) {
	if !strings.HasPrefix(bootstrapTenantJSON, "jsonb_build_object(") || strings.Contains(bootstrapTenantJSON, "to_jsonb") {
		t.Fatalf("the tenant row must be built column by column, got %s", bootstrapTenantJSON)
	}
	for _, col := range []string{
		"oidc_client_secret_enc", "oidc_client_id", "oidc_issuer", "oidc_domain_allowlist",
		"oidc_trust_provider_email", "created_by", "created_by_id",
	} {
		if strings.Contains(bootstrapTenantJSON, "'"+col+"'") {
			t.Errorf("bootstrap tenant rows carry %s", col)
		}
	}
	for _, col := range []string{"id", "name", "code", "host", "logo_url", "settings", "subscription_plan", "mfa_enforcement", "oidc_enabled"} {
		if !strings.Contains(bootstrapTenantJSON, "'"+col+"', t."+col) {
			t.Errorf("the app shell reads %s from the tenant row", col)
		}
	}
}
