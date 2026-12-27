package authhttp

import (
	"container/list"
	"context"
	"sync"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/captcha"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	oidcclient "github.com/LinearBits/linear-erp/internal/platform/authcore/oidc"
	"github.com/LinearBits/linear-erp/internal/platform/config"
)

type tenantOIDCCacheEntry struct {
	cfg    oidcclient.Config
	client *oidcclient.Client
}

// AuthHandler serves the auth HTTP endpoints over the auth services in [Deps].
type AuthHandler struct {
	sessions        Sessions
	mfa             MFA
	users           Users
	credentials     Credentials
	captcha         CaptchaVerifier
	jwtMgr          *platformauth.JWTManager
	auditWriter     audit.Writer
	appName         string
	appEnv          config.Env
	handoff         *platformauth.HandoffCodeStore
	oidcClient      *oidcclient.Client
	oidcStateStore  oidcclient.StateStore
	tenantOIDC      TenantOIDCLoader
	tenantSSOConfig TenantSSOConfigUpdater
	corsOrigins     []string // allowed CORS origins; used to validate OIDC redirect_uri
	demoRequests    DemoRequestSink

	// tenantOIDCClients keeps a bounded LRU cache of clients per tenant OIDC
	// setting. A client holds its pending login states, so the one that issued
	// the authorization URL must also serve the callback.
	tenantOIDCMu      sync.Mutex
	tenantOIDCCap     int
	tenantOIDCOrder   list.List
	tenantOIDCClients map[oidcclient.Config]*list.Element
}

// NewAuthHandler returns a handler over deps; the With* methods add the
// optional collaborators.
func NewAuthHandler(
	deps Deps,
	jwtMgr *platformauth.JWTManager,
	auditWriter audit.Writer,
) *AuthHandler {
	return &AuthHandler{
		sessions:    deps.Sessions,
		mfa:         deps.MFA,
		users:       deps.Users,
		credentials: deps.Credentials,
		jwtMgr:      jwtMgr,
		auditWriter: auditWriter,
		// In process until the module installs the Redis-backed store;
		// staging and production require Redis.
		handoff: platformauth.NewHandoffCodeStore(nil),
		captcha: captcha.NewTurnstile("", ""),
	}
}

// CaptchaVerifier checks a CAPTCHA token (captcha.Turnstile in production).
type CaptchaVerifier interface {
	Enabled() bool
	SiteKey() string
	Verify(ctx context.Context, token, remoteIP string) error
}

// WithCaptcha sets the CAPTCHA verifier used on login.
func (h *AuthHandler) WithCaptcha(v CaptchaVerifier) *AuthHandler {
	h.captcha = v
	return h
}

func (h *AuthHandler) WithAppInfo(appName string, appEnv config.Env) *AuthHandler {
	h.appName = appName
	h.appEnv = appEnv
	return h
}

func (h *AuthHandler) WithHandoffStore(store *platformauth.HandoffCodeStore) *AuthHandler {
	h.handoff = store
	return h
}

// WithCORSOrigins registers the allowed CORS origins so that HandleOIDCConfig
// can validate the redirect_uri's origin against the configured allowlist.
// Call this during handler construction (e.g. in module.go buildHandler).
func (h *AuthHandler) WithCORSOrigins(origins []string) *AuthHandler {
	h.corsOrigins = origins
	return h
}
