package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *DefaultService) GetTenantSsoConfig(ctx context.Context, _ struct{}) (*types.TenantSsoConfigResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetTenantSsoConfig")
	defer span.End()
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return nil, err
	}
	var enabled, trustEmail bool
	var label, issuer, clientID, secretEnc, host string
	var allowlist json.RawMessage
	err = postgres.Querier(ctx, s.dbPool).QueryRow(ctx,
		`SELECT COALESCE(oidc_enabled, FALSE), COALESCE(oidc_provider_label, ''),
		        COALESCE(oidc_issuer, ''), COALESCE(oidc_client_id, ''),
		        COALESCE(oidc_client_secret_enc, ''), COALESCE(oidc_domain_allowlist, '[]'::jsonb),
		        oidc_trust_provider_email, COALESCE(host, '')
		 FROM tenants WHERE id = $1 AND deleted_at IS NULL`,
		scope.TenantID,
	).Scan(&enabled, &label, &issuer, &clientID, &secretEnc, &allowlist, &trustEmail, &host)
	if err != nil {
		return nil, s.LogDomainError(ctx, "sso_config", err)
	}
	var domains []string
	if len(allowlist) > 0 {
		if err := json.Unmarshal(allowlist, &domains); err != nil {
			return nil, s.LogDomainError(ctx, "sso_config", fmt.Errorf("oidc domain allowlist: %w", err))
		}
	}
	return &types.TenantSsoConfigResponse{
		Enabled:            enabled,
		ProviderLabel:      label,
		Issuer:             issuer,
		ClientID:           clientID,
		HasClientSecret:    strings.TrimSpace(secretEnc) != "",
		DomainAllowlist:    domains,
		SignInRedirectURI:  s.workspaceSignInURI(host),
		TrustProviderEmail: trustEmail,
	}, nil
}

// workspaceSignInURI is the address the identity provider sends people back
// to, and so the redirect URI to register with it: the sign-in page on the
// workspace's own address. It is a path only when the server does not know
// where the app is served (the page then completes it with its origin).
func (s *DefaultService) workspaceSignInURI(host string) string {
	if origin := platformhttp.WorkspaceOrigin(s.cfg.AppBaseURL, s.cfg.AppBaseDomain, host); origin != "" {
		return origin + "/login"
	}
	return "/login"
}

func (s *DefaultService) UpdateTenantSsoConfig(ctx context.Context, req types.UpdateTenantSsoConfigRequest) (*types.TenantSsoConfigResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.UpdateTenantSsoConfig")
	defer span.End()
	scope, err := requireWorkspaceAdmin(ctx)
	if err != nil {
		return nil, err
	}

	if s.linearBitsSignIn && req.Enabled != nil && *req.Enabled {
		return nil, apperr.Conflict("people sign in with their LinearBits account, which cannot use a company's own sign-in yet, so it cannot be turned on for the workspace")
	}

	sets := []string{"updated_at = NOW()"}
	args := []any{scope.TenantID}
	argN := 2

	if req.Enabled != nil {
		sets = append(sets, fmt.Sprintf("oidc_enabled = $%d", argN))
		args = append(args, *req.Enabled)
		argN++
	}
	if req.ProviderLabel != nil {
		sets = append(sets, fmt.Sprintf("oidc_provider_label = $%d", argN))
		args = append(args, strings.TrimSpace(*req.ProviderLabel))
		argN++
	}
	if req.Issuer != nil {
		sets = append(sets, fmt.Sprintf("oidc_issuer = $%d", argN))
		args = append(args, strings.TrimSpace(*req.Issuer))
		argN++
	}
	if req.ClientID != nil {
		sets = append(sets, fmt.Sprintf("oidc_client_id = $%d", argN))
		args = append(args, strings.TrimSpace(*req.ClientID))
		argN++
	}
	if req.ClientSecret != nil && strings.TrimSpace(*req.ClientSecret) != "" {
		enc, err := s.encryptWorkspaceSecret(scope.TenantID, *req.ClientSecret)
		if err != nil {
			return nil, apperr.Internal("encrypt oidc client secret", err)
		}
		sets = append(sets, fmt.Sprintf("oidc_client_secret_enc = $%d", argN))
		args = append(args, enc)
		argN++
	}
	if req.DomainAllowlist != nil {
		raw, _ := json.Marshal(req.DomainAllowlist)
		sets = append(sets, fmt.Sprintf("oidc_domain_allowlist = $%d::jsonb", argN))
		args = append(args, string(raw))
		argN++
	}
	if req.TrustProviderEmail != nil {
		sets = append(sets, fmt.Sprintf("oidc_trust_provider_email = $%d", argN))
		args = append(args, *req.TrustProviderEmail)
	}

	if len(sets) == 1 {
		return s.GetTenantSsoConfig(ctx, struct{}{})
	}

	// Validate the active provider before enabling or changing its identity.
	if req.Issuer != nil || req.ClientID != nil || (req.Enabled != nil && *req.Enabled) {
		current, err := s.GetTenantSsoConfig(ctx, struct{}{})
		if err != nil {
			return nil, err
		}
		issuerToCheck := ""
		if req.Issuer != nil {
			issuerToCheck = strings.TrimSpace(*req.Issuer)
		} else if current != nil {
			issuerToCheck = strings.TrimSpace(current.Issuer)
		}
		enabled := current != nil && current.Enabled
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		if enabled {
			if issuerToCheck == "" {
				return nil, apperr.BadRequest("issuer is required")
			}
			clientID := strings.TrimSpace(current.ClientID)
			if req.ClientID != nil {
				clientID = strings.TrimSpace(*req.ClientID)
			}
			if clientID == "" {
				return nil, apperr.BadRequest("client_id is required for SSO")
			}
			if !current.HasClientSecret && (req.ClientSecret == nil || strings.TrimSpace(*req.ClientSecret) == "") {
				return nil, apperr.BadRequest("client_secret is required for SSO")
			}
			if req.Issuer != nil || (req.Enabled != nil && *req.Enabled) {
				if err := validateOIDCIssuer(ctx, issuerToCheck); err != nil {
					return nil, apperr.BadRequest(err.Error())
				}
			}
		}
	}

	query := fmt.Sprintf(`UPDATE tenants SET %s WHERE id = $1 AND deleted_at IS NULL`, strings.Join(sets, ", "))
	secretReplaced := req.ClientSecret != nil && strings.TrimSpace(*req.ClientSecret) != ""
	return s.changeSsoConfig(ctx, scope.TenantID, "update", secretReplaced, query, args...)
}

// changeSsoConfig runs query on the workspace and records in the same
// transaction how its single sign-on changed, and returns the result. The client
// secret is only ever recorded as replaced.
func (s *DefaultService) changeSsoConfig(ctx context.Context, tenantID, action string, secretReplaced bool, query string, args ...any) (*types.TenantSsoConfigResponse, error) {
	var saved *types.TenantSsoConfigResponse
	err := postgres.WithAudit(ctx, s.dbPool, func(ctx context.Context) (*audit.Entry, error) {
		q := postgres.Querier(ctx, s.dbPool)
		if _, err := q.Exec(ctx, `SELECT 1 FROM tenants WHERE id = $1 FOR UPDATE`, tenantID); err != nil {
			return nil, err
		}
		old, err := s.GetTenantSsoConfig(ctx, struct{}{})
		if err != nil {
			return nil, err
		}
		if _, err := q.Exec(ctx, query, args...); err != nil {
			return nil, err
		}
		if saved, err = s.GetTenantSsoConfig(ctx, struct{}{}); err != nil {
			return nil, err
		}
		before, after := ssoAuditFields(old), ssoAuditFields(saved)
		if secretReplaced {
			before["credential"], after["credential"] = "earlier one", "replaced"
			if !old.HasClientSecret {
				before["credential"], after["credential"] = nil, "added"
			}
		}
		return workspaceSecurityEntry(ctx, "SingleSignOn", tenantID, action, before, after), nil
	})
	if err != nil {
		return nil, s.LogDomainError(ctx, "sso_config", err)
	}
	return saved, nil
}

func ssoAuditFields(c *types.TenantSsoConfigResponse) map[string]any {
	return map[string]any{
		"enabled":              c.Enabled,
		"provider_label":       c.ProviderLabel,
		"issuer":               c.Issuer,
		"client_id":            c.ClientID,
		"allowed_domains":      strings.Join(c.DomainAllowlist, ", "),
		"trust_provider_email": c.TrustProviderEmail,
	}
}

func (s *DefaultService) DeleteTenantSsoConfig(ctx context.Context, _ struct{}) (*types.TenantSsoConfigResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.DeleteTenantSsoConfig")
	defer span.End()
	scope, err := requireWorkspaceAdmin(ctx)
	if err != nil {
		return nil, err
	}
	return s.changeSsoConfig(ctx, scope.TenantID, "delete", false,
		`UPDATE tenants SET oidc_enabled = FALSE, oidc_provider_label = NULL, oidc_issuer = NULL,
		 oidc_client_id = NULL, oidc_client_secret_enc = NULL, oidc_domain_allowlist = '[]'::jsonb,
		 oidc_trust_provider_email = FALSE, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`,
		scope.TenantID,
	)
}
