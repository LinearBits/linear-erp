package workflowhttp

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
)

// JWTValidator is the minimal JWT contract the WS endpoint needs to authenticate
// browser WebSocket upgrades (which cannot send an Authorization header).
// Satisfied by appdeps.JWTManager.
type JWTValidator interface {
	ValidateToken(ctx context.Context, tokenString string) (*authclaims.Claims, error)
}

// Routes holds what the workflow routes share: the token validator of the
// WebSocket endpoint and the browser origins allowed to call the public routes.
type Routes struct {
	JWT         JWTValidator
	CORSOrigins []string
}

// NewRoutes creates the shared workflow route configuration.
func NewRoutes(jwt JWTValidator, corsOrigins []string) *Routes {
	return &Routes{JWT: jwt, CORSOrigins: corsOrigins}
}

// IsAllowedOrigin reports whether origin is on the configured CORS allow-list.
// It is the one origin rule of the module: the WebSocket upgrade and plugin
// assets decide with it. CORS for the public routes is the router-wide
// handler (platformhttp.CommonMiddleware), which applies the same rule.
func (h *Routes) IsAllowedOrigin(origin string) bool {
	return platformhttp.IsAllowedCORSOrigin(origin, h.CORSOrigins)
}

// Requests per minute one client IP may send to one workflow's public entry
// point. They are separate from the shared public limiter, so a noisy caller
// of one workflow cannot starve another.
const (
	httpTriggerPerMinute = 30
	// httpTriggerCallerPerMinute bounds one caller across every workflow id
	// of a tenant. The per-workflow limit alone is keyed by an id the caller
	// chooses: trying ids one after another would never meet it, and each
	// try costs a lookup before the signature can be checked.
	httpTriggerCallerPerMinute = 120
	shareLinkPerMinute         = 60
)

// PublicHandlers serves the unauthenticated workflow entry points.
type PublicHandlers interface {
	TriggerHTTP(http.ResponseWriter, *http.Request)
	GetPublicSharedWorkflow(http.ResponseWriter, *http.Request)
	ServeWS(http.ResponseWriter, *http.Request)
}

// MountPublic registers the workflow routes that carry no JWT: the signed
// HTTP webhook (limited per workflow and client IP), the
// share-link reader, and the studio WebSocket (authenticated by a one-time
// ticket in its handshake, so it takes no rate-limit wrapper that would hide
// the connection hijack).
func (h *Routes) MountPublic(r chi.Router, handlers PublicHandlers) {
	r.With(perCallerLimit("workflow_http_trigger_caller", httpTriggerCallerPerMinute),
		perWorkflowLimit("workflow_http_trigger", httpTriggerPerMinute)).
		Post("/trigger/{tenantId}/workflows/{id}", handlers.TriggerHTTP)
	// The link_token lookup is indexed; the limit defends against token
	// guessing and burst amplification regardless.
	r.With(ratelimit.RateLimitMiddleware(shareLinkPerMinute)).Get("/share/{token}", handlers.GetPublicSharedWorkflow)

	r.Get("/tenants/{tenantId}/ws/{workflowId}", handlers.ServeWS)
}

// perWorkflowLimit keeps one bucket per workflow and client IP.
func perWorkflowLimit(policy string, perMinute int) func(http.Handler) http.Handler {
	return ratelimit.KeyRateLimit(policy, perMinute, func(r *http.Request) string {
		return chi.URLParam(r, "tenantId") + ":" + chi.URLParam(r, "id") + ":" + platformhttp.ClientIP(r)
	})
}

func perCallerLimit(policy string, perMinute int) func(http.Handler) http.Handler {
	return ratelimit.KeyRateLimit(policy, perMinute, func(r *http.Request) string {
		return chi.URLParam(r, "tenantId") + ":" + platformhttp.ClientIP(r)
	})
}
