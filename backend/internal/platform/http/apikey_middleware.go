package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type verifiedAPIKeyScopeContextKey struct{}

// VerifiedAPIKey is a key that may be used now, and what it may do.
type VerifiedAPIKey struct {
	CompanyID, TenantID, KeyID string
	Scopes                     []string
	// RequestsPerMinute is the key's own budget; 0 leaves it the server's.
	RequestsPerMinute int
}

// APIKeyVerifier verifies a raw API key.
type APIKeyVerifier interface {
	Verify(ctx context.Context, rawKey string) (VerifiedAPIKey, error)
}

type apiKeyBudgetContextKey struct{}

// APIKeyRequestsPerMinute is the budget the request's API key has of its own,
// 0 when it has none.
func APIKeyRequestsPerMinute(ctx context.Context) int {
	n, _ := ctx.Value(apiKeyBudgetContextKey{}).(int)
	return n
}

// APIKeyMiddleware authenticates requests using company API keys.
// It checks for keys in the Authorization header (Bearer lb_...) or X-API-Key header.
// If a valid key is found, it sets synthetic JWT claims in the context and the
// request continues. If no API key header is present, the request passes through
// to the next handler (typically JWT auth middleware).
func APIKeyMiddleware(verifier APIKeyVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawKey := extractAPIKey(r)
			if rawKey == "" {
				// No API key header — fall through to JWT auth.
				next.ServeHTTP(w, r)
				return
			}

			ctx := logging.WithOperation(r.Context(), "auth", "apikey.validate")

			key, err := verifier.Verify(ctx, rawKey)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "auth.apikey.validation_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "http.APIKeyMiddleware"),
				)
				RespondError(w, r, apperr.Unauthorized("invalid API key"))
				return
			}
			companyID := strings.TrimSpace(key.CompanyID)
			tenantID := strings.TrimSpace(key.TenantID)
			keyID := strings.TrimSpace(key.KeyID)
			if companyID == "" || tenantID == "" || keyID == "" {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "auth.apikey.validation_failed",
					slog.String(logging.FieldFailureReason, "missing_scope_metadata"),
					slog.Bool("missing_company_id", companyID == ""),
					slog.Bool("missing_tenant_id", tenantID == ""),
					slog.Bool("missing_key_id", keyID == ""),
					slog.String(logging.FieldFailureLocation, "http.APIKeyMiddleware"),
				)
				RespondError(w, r, apperr.Unauthorized("invalid API key"))
				return
			}

			// Reject keys presented on a different tenant host than the key was minted
			// for. HostTenantMiddleware runs before this middleware and may have already
			// resolved the request host into scope.TenantID.
			hostTenantID := strings.TrimSpace(tenant.FromContext(r.Context()).TenantID)
			keyTenantID := strings.TrimSpace(tenantID)
			if hostTenantID != "" && keyTenantID != "" && hostTenantID != keyTenantID {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "auth.apikey.tenant_host_mismatch",
					slog.String("host_tenant_id", hostTenantID),
					slog.String("key_tenant_id", keyTenantID),
					slog.String("key_id", keyID),
					slog.String(logging.FieldFailureLocation, "http.APIKeyMiddleware"),
				)
				RespondError(w, r, apperr.Forbidden("API key is not valid for this tenant host"))
				return
			}

			// Build synthetic claims for the API key.
			apiClaims := &platformauth.Claims{
				UserID:       "apikey:" + keyID,
				TenantID:     tenantID,
				CompanyID:    companyID,
				Role:         "api_key",
				BaseRoleType: "api_key",
				APIScopes:    key.Scopes,
			}

			ctx = withAuthenticatedClaimsContext(ctx, apiClaims)
			scope := tenant.FromContext(ctx)
			scope.TenantID = tenantID
			scope.CompanyID = companyID
			scope.UserID = apiClaims.UserID
			// A key acts by its own scopes, never by a role.
			scope = scope.WithRole(apiClaims.Role)
			scope.BaseRoleType = apiClaims.BaseRoleType
			ctx = tenant.WithScope(ctx, scope)
			ctx = context.WithValue(ctx, verifiedAPIKeyScopeContextKey{}, companyAccessKey{userID: scope.UserID, tenantID: tenantID, companyID: companyID})
			ctx = context.WithValue(ctx, apiKeyBudgetContextKey{}, key.RequestsPerMinute)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// extractAPIKey extracts an API key from the request.
// Checks:
//  1. Authorization: Bearer lb_...
//  2. X-API-Key: lb_...
func extractAPIKey(r *http.Request) string {
	// Check Authorization header for Bearer token with lb_ prefix.
	if auth := r.Header.Get("Authorization"); auth != "" {
		const prefix = "Bearer "
		if len(auth) > len(prefix) && auth[:len(prefix)] == prefix {
			token := auth[len(prefix):]
			if strings.HasPrefix(token, "lb_") {
				return token
			}
		}
	}

	// Check X-API-Key header.
	if key := r.Header.Get("X-API-Key"); strings.HasPrefix(key, "lb_") {
		return key
	}

	return ""
}
