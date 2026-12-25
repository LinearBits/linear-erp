package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

func validateOIDCIssuer(ctx context.Context, issuer string) error {
	issuer = strings.TrimSpace(issuer)
	if issuer == "" {
		return fmt.Errorf("issuer is required")
	}
	// The issuer URL is tenant-admin-supplied, so discovery must go through the
	// SSRF-hardened client — otherwise a crafted issuer (e.g. 169.254.169.254 or
	// an internal service) would let the server fetch internal/cloud-metadata
	// endpoints via /.well-known/openid-configuration.
	discoveryCtx := oidc.ClientContext(ctx, safehttp.NewClient(5*time.Second))
	_, err := oidc.NewProvider(discoveryCtx, strings.TrimRight(issuer, "/"))
	if err != nil {
		return fmt.Errorf("oidc discovery failed: %w", err)
	}
	return nil
}

// LoadTenantOIDCForHost resolves tenant SSO settings for the login workspace host.
func (s *DefaultService) LoadTenantOIDCForHost(ctx context.Context, workspaceHost string) (*plugincaps.TenantOIDCRuntimeConfig, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.LoadTenantOIDCForHost")
	defer span.End()
	host := strings.TrimSpace(strings.ToLower(workspaceHost))
	if host == "" {
		return nil, nil
	}
	t, err := s.systemRepo.GetTenantByHosts(ctx, []string{host})
	if err != nil || t == nil {
		return nil, err
	}
	return s.loadTenantOIDCByID(ctx, t.ID)
}

// LoadTenantOIDCForTenantID resolves tenant SSO settings by tenant primary key.
func (s *DefaultService) LoadTenantOIDCForTenantID(ctx context.Context, tenantID string) (*plugincaps.TenantOIDCRuntimeConfig, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.LoadTenantOIDCForTenantID")
	defer span.End()
	return s.loadTenantOIDCByID(ctx, strings.TrimSpace(tenantID))
}

func (s *DefaultService) loadTenantOIDCByID(ctx context.Context, tenantID string) (*plugincaps.TenantOIDCRuntimeConfig, error) {
	if tenantID == "" {
		return nil, nil
	}
	var enabled, trustEmail bool
	var label, issuer, clientID, secretEnc string
	var allowlist json.RawMessage
	err := s.dbPool.QueryRow(ctx,
		`SELECT COALESCE(t.oidc_enabled, FALSE), COALESCE(t.oidc_provider_label, ''),
		        COALESCE(t.oidc_issuer, ''), COALESCE(t.oidc_client_id, ''),
		        COALESCE(s.oidc_client_secret_enc, ''), COALESCE(t.oidc_domain_allowlist, '[]'::jsonb),
		        t.oidc_trust_provider_email
		 FROM tenants t
		 LEFT JOIN tenant_oidc_secrets s ON s.tenant_id = t.id
		 WHERE t.id = $1 AND t.deleted_at IS NULL`,
		tenantID,
	).Scan(&enabled, &label, &issuer, &clientID, &secretEnc, &allowlist, &trustEmail)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, nil
	}
	secret, err := s.decryptWorkspaceSecret(tenantID, secretEnc)
	if err != nil || secret == "" {
		return nil, fmt.Errorf("tenant oidc client secret unavailable")
	}
	var domains []string
	if len(allowlist) > 0 && string(allowlist) != "null" {
		if err := json.Unmarshal(allowlist, &domains); err != nil {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"system.oauth_oidc_domain_allowlist_corrupt",
				slog.String("tenant_id", tenantID),
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "system.service.loadTenantOIDCByID"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			)
			return nil, fmt.Errorf("tenant oidc domain allowlist corrupt: %w", err)
		}
	}
	cfg := &plugincaps.TenantOIDCRuntimeConfig{
		Issuer:             issuer,
		ClientID:           clientID,
		ClientSecret:       secret,
		ProviderLabel:      label,
		DomainAllowlist:    domains,
		TrustProviderEmail: trustEmail,
	}
	if strings.TrimSpace(cfg.Issuer) == "" || strings.TrimSpace(cfg.ClientID) == "" {
		return nil, fmt.Errorf("tenant oidc config incomplete")
	}
	return cfg, nil
}
