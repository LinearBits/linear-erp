package auth

import (
	"context"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	"github.com/LinearBits/linear-erp/internal/modules/auth/duties"
	authfunctions "github.com/LinearBits/linear-erp/internal/modules/auth/functions"
	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	oidcclient "github.com/LinearBits/linear-erp/internal/platform/authcore/oidc"
	"github.com/LinearBits/linear-erp/internal/platform/captcha"
	"github.com/LinearBits/linear-erp/internal/platform/demorequests"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// AuthModule implements pluginkit.Module for the auth domain.
type AuthModule struct {
	pluginkit.NoOpMethods
	deps           pluginkit.ServiceDeps
	svc            *Services
	moduleServices pluginkit.ModuleServices
	handlerOnce    sync.Once
	handler        *authhttp.AuthHandler
}

// NewModule returns the auth module over its services.
func NewModule(deps pluginkit.ServiceDeps, svc *Services, ms pluginkit.ModuleServices) *AuthModule {
	return &AuthModule{deps: deps, svc: svc, moduleServices: ms}
}

// httpHandler returns the module's one HTTP handler. The protected and the
// public routes share it, so what it keeps in process (handoff codes without
// Redis, pending OIDC logins) is the same on both.
func (m *AuthModule) httpHandler() *authhttp.AuthHandler {
	m.handlerOnce.Do(func() { m.handler = m.buildHandler() })
	return m.handler
}

func (m *AuthModule) buildHandler() *authhttp.AuthHandler {
	auditWriter := m.deps.Audit
	var jwtMgr *platformauth.JWTManager
	if j, ok := m.deps.JWT.(*platformauth.JWTManager); ok {
		jwtMgr = j
	}

	h := authhttp.NewAuthHandler(m.svc.HTTPDeps(), jwtMgr, auditWriter).
		WithCaptcha(captcha.NewTurnstile(m.deps.Config.TurnstileSiteKey, m.deps.Config.TurnstileSecret).
			WithExpectations(loginCaptchaExpectations(m.deps.Config))).
		WithAppInfo(m.deps.Config.AppName, m.deps.Config.AppEnv).
		WithOIDCClient(oidcclient.NewClient(oidcclient.Config{
			Issuer:             m.deps.Config.OIDCIssuer,
			ClientID:           m.deps.Config.OIDCClientID,
			ClientSecret:       m.deps.Config.OIDCClientSecret,
			ProviderLabel:      m.deps.Config.OIDCProviderLabel,
			TrustProviderEmail: m.deps.Config.OIDCTrustProviderEmail,
		})).
		WithOIDCStateStore(oidcclient.NewRedisStateStore(m.deps.Redis))

	if loader, found := pluginkit.MustExtensionAs[authhttp.TenantOIDCLoader](m.moduleServices, "auth", pluginkit.ModuleServiceSystem); found {
		h = h.WithTenantOIDCLoader(loader)
	}
	if updater, found := pluginkit.MustExtensionAs[authhttp.TenantSSOConfigUpdater](m.moduleServices, "auth", pluginkit.ModuleServiceSystem); found {
		h = h.WithTenantSSOConfigUpdater(updater)
	}

	if !m.deps.Embedded {
		if store, ok := m.deps.HandoffStore.(*platformauth.HandoffCodeStore); ok && store != nil {
			h = h.WithHandoffStore(store)
		} else {
			h = h.WithHandoffStore(platformauth.NewHandoffCodeStore(m.deps.Redis))
		}
	}
	if m.deps.DB != nil {
		h = h.WithDemoRequestSink(demorequests.NewStore(m.deps.DB))
	}
	// Activate OIDC redirect_uri origin allowlisting (defense-in-depth open-redirect guard).
	// An empty list fails closed — OIDC config rejects the redirect_uri.
	h = h.WithCORSOrigins(m.deps.Config.CORSOrigins)
	return h
}

// HTTPDeps are the services the auth HTTP handlers call.
func (s *Services) HTTPDeps() authhttp.Deps {
	return authhttp.Deps{Sessions: s.Session, MFA: s.MFA, Users: s.Users, Credentials: s.Credentials}
}

// FunctionDeps are the services the auth named functions call.
func (s *Services) FunctionDeps() authfunctions.Deps {
	return authfunctions.Deps{Users: s.Users, Credentials: s.Credentials, RBAC: s.RBAC, Sessions: s.Session}
}

// stopper is satisfied by *resilience.DistributedRateLimiter so Shutdown can
// stop the eviction goroutine without importing the resilience package.
type stopper interface{ Stop() }

// Shutdown implements pluginkit.Shutdowner. It drains background goroutines
// (e.g. post-logout event publishing) before the DB pool and Redis close.
func (m *AuthModule) Shutdown(ctx context.Context) error {
	drainErr := m.svc.Drain(ctx)
	// Stop the eviction goroutine of the in-memory rate-limiter fallback.
	if s, ok := m.svc.rateLimiter.(stopper); ok {
		s.Stop()
	}
	return drainErr
}

func init() {
	pluginkit.RegisterModule(authManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		ms := pluginkit.MustModuleServices(container, "auth")
		svc := EnsureExtension(deps, ms)
		return NewModule(deps, svc, ms)
	})
}

func (m *AuthModule) Name() string { return "auth" }

func (m *AuthModule) RegisterFunctions(registry any) {
	deps := m.svc.FunctionDeps()
	deps.ManagedByLinearBits = m.deps.Embedded
	authfunctions.RegisterFunctions(functions.MustRegistry(registry, "auth"), deps)
	duties.RegisterFunctions(functions.MustRegistry(registry, "auth"), m.svc.Duties)
}

func (m *AuthModule) RegisterRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "auth")
	authHandler := m.httpHandler()

	// The routes that act on the caller's own account refuse an API key.
	person := authhttp.PersonOnly

	r.Get("/auth/me", authHandler.HandleMe)
	r.Get("/auth/session-policy", authHandler.HandleSessionPolicy)
	r.Get("/auth/permission-revision", authHandler.HandlePermissionRevision)
	r.Get("/auth/mfa/status", person(authHandler.HandleMFAStatus))
	r.Post("/auth/mfa/setup", person(authHandler.HandleMFASetup))
	r.Post("/auth/mfa/confirm", person(authHandler.HandleMFAConfirm))
	r.Post("/auth/mfa/disable", person(authHandler.HandleMFADisable))
	r.Post("/auth/mfa/recovery-codes", person(authHandler.HandleMFARecoveryCodes))
	r.Patch("/auth/me", person(authHandler.HandleUpdateMe))
	r.Put("/users/me/developer-mode", person(authHandler.HandleDeveloperMode))
	r.Post("/auth/logout", authHandler.HandleLogout)
	r.Post("/auth/switch-company", person(authHandler.HandleSwitchCompany))
	if !m.deps.Embedded {
		// Standalone ERP session endpoints are omitted when embedded inside Linear Pad
		// where Pad's session cookie is the single root of user trust.
		r.Post("/auth/change-password", person(authHandler.HandleChangePassword))
		r.Post("/auth/handoff", person(authHandler.HandleCreateHandoffCode))
		r.Post("/auth/admin/jwt/rotate", authHandler.HandleRotateJWTTenant)
		r.Post("/auth/admin/oidc/config", authHandler.HandleUpsertTenantOIDCConfig)
	}
}

// A visitor sends a demo request once; five per ten minutes from one address
// leaves room for a shared office address and stops a script.
const (
	demoRequestsPerWindow = 5
	demoRequestWindow     = 10 * time.Minute
)

func (m *AuthModule) RegisterPublicRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "auth")
	authHandler := m.httpHandler()

	r.Post("/public-settings", authHandler.HandlePublicSettings)
	// Its own bucket: demo requests must not use up the address's sign-in budget.
	demoRL := ratelimit.PublicFormRateLimitMiddleware(m.deps.Redis, "demo_request", demoRequestsPerWindow, demoRequestWindow)
	r.With(demoRL).Post("/demo-request", authHandler.HandleDemoRequest)
	if !m.deps.Embedded {
		loginRL := ratelimit.LoginRateLimitMiddleware(m.deps.Redis, m.deps.Config.LoginRateLimit)
		r.With(loginRL).Post("/auth/login", authHandler.HandleLogin)
		r.With(loginRL).Post("/auth/refresh", authHandler.HandleRefreshToken)
		r.With(loginRL).Post("/auth/session-logout", authHandler.HandleSessionLogout)
		r.With(loginRL).Post("/auth/mfa/enrollment/begin", authHandler.HandleLoginMFAEnrollmentBegin)
		r.With(loginRL).Post("/auth/mfa/enrollment/confirm", authHandler.HandleLoginMFAEnrollmentConfirm)
		r.Get("/auth/oidc/config", authHandler.HandleOIDCConfig)
		r.With(loginRL).Post("/auth/oidc/callback", authHandler.HandleOIDCCallback)
		r.With(loginRL).Post("/auth/oidc/mfa", authHandler.HandleOIDCMFA)
		r.With(loginRL).Post("/auth/handoff/redeem", authHandler.HandleRedeemHandoffCode)
	}
}

func (m *AuthModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	reg := pluginkit.MustRegistry(registry)
	crudPort := m.deps.CRUD
	// Assert the narrow OIDC loader port — not system/types.Service — so auth
	// does not take a cross-module import (design-patterns G2).
	oidcLoader, _ := pluginkit.MustExtensionAs[capabilities.TenantOIDCConfigLoader](extensions, "system", pluginkit.ModuleServiceSystem)
	pluginkit.RegisterCapabilityBindings(reg,
		pluginkit.BindCapability(plugincaps.CapAuthorization,
			capabilities.NewAuthorizationPort(crudPort, capabilities.NewAuthcorePermissionEngine())),
		pluginkit.BindCapability(plugincaps.CapCompanyActing, capabilities.NewCompanyActingPort(crudPort)),
		pluginkit.BindCapability(plugincaps.CapUserLookup, capabilities.NewUserLookupPort(m.svc.userRepo)),
		pluginkit.BindCapability(plugincaps.CapUserWrite,
			capabilities.NewUserWritePort(m.svc.userRepo, m.svc.Users, m.svc.Credentials, m.svc.RBAC)),
		pluginkit.BindCapability(plugincaps.CapOIDCConfig, capabilities.NewOIDCConfigPort(oidcLoader)),
		pluginkit.BindCapability(plugincaps.CapAuthService, capabilities.NewAuthServicePort(m.svc.Users, m.svc.Credentials)),
	)
}
