package erp

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	erphttpport "github.com/LinearBits/linear-bits/shared/erpcontract/httpport"
	"github.com/LinearBits/linear-bits/shared/flagsync"
	sharedlogging "github.com/LinearBits/linear-bits/shared/logging"
	"github.com/LinearBits/linear-bits/shared/serviceauth"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	erpapp "github.com/LinearBits/linear-erp/internal/platform/app"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// StandalonePortsConfig configures HTTP clients and service auth used when
// Linear ERP runs as a standalone backend without sharing Core Platform's DB.
type StandalonePortsConfig struct {
	CorePlatformURL     string
	ServiceJWTSecret    string
	ServiceIssuer       string
	ServiceAudience     string
	HTTPClient          *http.Client
	FeatureFlagDefaults map[string]bool
	RevenueEnabled      bool
	RevenueTenantCode   string
	RevenueCompanyCode  string
	RevenuePollInterval time.Duration
}

// StandalonePorts wires transport-agnostic HTTP clients backed by
// shared/erpcontract/httpport, shared/flagsync, and shared/serviceauth.
type StandalonePorts struct {
	Client   *erphttpport.Client
	Flags    *flagsync.Gate
	Verifier *serviceauth.Verifier
	Signer   *serviceauth.Signer
	cfg      StandalonePortsConfig
}

// LoadStandalonePortsConfigFromEnv reads federation and background consumer
// settings for standalone ERP execution from the environment.
func LoadStandalonePortsConfigFromEnv() StandalonePortsConfig {
	coreURL := strings.TrimSpace(os.Getenv("CORE_API_URL"))
	if coreURL == "" {
		coreURL = strings.TrimSpace(os.Getenv("CORE_PLATFORM_URL"))
	}
	return StandalonePortsConfig{
		CorePlatformURL:    coreURL,
		ServiceJWTSecret:   strings.TrimSpace(os.Getenv("INTERNAL_SERVICE_JWT_SECRET")),
		RevenueEnabled:     envBoolDefault("ERP_PLATFORM_REVENUE_ENABLED", false),
		RevenueTenantCode:  strings.TrimSpace(os.Getenv("ERP_PLATFORM_REVENUE_TENANT_CODE")),
		RevenueCompanyCode: strings.TrimSpace(os.Getenv("ERP_PLATFORM_REVENUE_COMPANY_CODE")),
	}
}

func envBoolDefault(key string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

// NewStandalonePorts constructs HTTP ports for standalone ERP execution.
func NewStandalonePorts(cfg StandalonePortsConfig) (*StandalonePorts, error) {
	if strings.TrimSpace(cfg.CorePlatformURL) == "" {
		return nil, errors.New("erp standalone ports: CORE_API_URL or CORE_PLATFORM_URL is required")
	}
	if strings.TrimSpace(cfg.ServiceJWTSecret) == "" {
		return nil, errors.New("erp standalone ports: INTERNAL_SERVICE_JWT_SECRET is required")
	}
	issuer := strings.TrimSpace(cfg.ServiceIssuer)
	if issuer == "" {
		issuer = "linear-erp"
	}
	signer, err := serviceauth.NewSigner(cfg.ServiceJWTSecret, issuer, 0)
	if err != nil {
		return nil, err
	}
	client, err := erphttpport.NewClient(erphttpport.Config{
		BaseURL:    cfg.CorePlatformURL,
		Signer:     signer,
		Audience:   cfg.ServiceAudience,
		HTTPClient: cfg.HTTPClient,
	})
	if err != nil {
		return nil, err
	}
	flagDefaults := cfg.FeatureFlagDefaults
	if flagDefaults == nil {
		flagDefaults = map[string]bool{
			"erp":                        true,
			"erp_self_serve_workspaces":  false,
			"jobs_customers":             false,
		}
	}
	flags, err := flagsync.New(flagsync.Config{
		BaseURL:    cfg.CorePlatformURL,
		Signer:     signer,
		Audience:   cfg.ServiceAudience,
		Scope:      sharedlogging.ScopeERP,
		Defaults:   flagDefaults,
		HTTPClient: cfg.HTTPClient,
	})
	if err != nil {
		return nil, err
	}
	verifier, err := serviceauth.NewVerifierWithIssuerScopes(
		cfg.ServiceJWTSecret,
		"linear-erp",
		map[string][]string{"linear-core": {sharedlogging.ScopeERP, sharedlogging.ScopePlatform}},
	)
	if err != nil {
		return nil, err
	}
	return &StandalonePorts{
		Client:   client,
		Flags:    flags,
		Verifier: verifier,
		Signer:   signer,
		cfg:      cfg,
	}, nil
}

// FeatureEnabled checks the synced Core Platform flag state, defaulting open
// only when standalone ports are nil (single-unit self-hosted shop without Core).
func (p *StandalonePorts) FeatureEnabled(ctx context.Context, key string) bool {
	if p == nil || p.Flags == nil {
		return true
	}
	return p.Flags.Enabled(ctx, key)
}

// PublicFeatureFlags returns a snapshot of flags relevant to standalone ERP UIs.
func (p *StandalonePorts) PublicFeatureFlags(ctx context.Context) map[string]bool {
	keys := []string{"erp", "erp_self_serve_workspaces", "jobs_customers"}
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = p.FeatureEnabled(ctx, k)
	}
	return out
}

// SessionResolver returns a PadSessionResolver that validates forwarded cookie
// headers over Core Platform's internal HTTP API.
func (p *StandalonePorts) SessionResolver() erpcontract.PadSessionResolver {
	return func(ctx context.Context, r *http.Request) (*erpcontract.PadIdentity, int, string) {
		if p == nil || p.Client == nil || r == nil {
			return nil, 0, ""
		}
		cookie := strings.TrimSpace(r.Header.Get("Cookie"))
		if cookie == "" {
			return nil, 0, ""
		}
		id, err := p.Client.ResolveSession(ctx, cookie)
		if err != nil {
			var statusErr *erphttpport.StatusError
			if errors.As(err, &statusErr) && statusErr.Status == http.StatusForbidden {
				return nil, http.StatusForbidden, statusErr.Message
			}
			return nil, http.StatusServiceUnavailable, "authentication service unavailable"
		}
		if id == nil {
			return nil, http.StatusUnauthorized, "unauthorized"
		}
		return id, 0, ""
	}
}

// PublishDomainEvent forwards an ERP domain event to Core Platform over HTTP.
func (p *StandalonePorts) PublishDomainEvent(ctx context.Context, eventType, tenantID, entityID string, payload map[string]any) error {
	if p == nil || p.Client == nil {
		return nil
	}
	return p.Client.PublishDomainEvent(ctx, eventType, tenantID, entityID, payload)
}

// OpenStandalone starts a standalone ERP Application wired to Core Platform's
// internal HTTP API, feature flag sync, native /api/erp/* bridge, custom-domain
// bootstrap routes, and background revenue consumer.
func OpenStandalone(cfg platformcfg.Config, ports *StandalonePorts) (*erpapp.Application, func(), error) {
	if ports == nil || ports.Client == nil {
		application, err := erpapp.New(cfg)
		return application, func() {}, err
	}
	rt := &Runtime{
		padSessionResolver: ports.SessionResolver(),
		sessionCache:       newSessionClaimsCache(),
		appBaseDomain:      strings.TrimSpace(strings.ToLower(cfg.AppBaseDomain)),
		maxOwnedWorkspaces: cfg.MaxOwnedWorkspaces,
	}
	rt.unregisterRBAC = platformauth.AddRBACInvalidationListener(func(ctx context.Context, _ string) {
		if tenantID := tenant.FromContext(ctx).TenantID; tenantID != "" {
			rt.sessionCache.forgetTenant(tenantID)
			return
		}
		rt.sessionCache.forgetAll()
	})
	workerCtx, workerCancel := context.WithCancel(context.Background())
	var closeOnce sync.Once
	cleanup := func() {
		closeOnce.Do(func() {
			workerCancel()
			if rt.unregisterRBAC != nil {
				rt.unregisterRBAC()
			}
		})
	}
	application, err := erpapp.NewWithOptions(cfg, erpapp.StandaloneOptions{
		SessionResolver:          rt.resolveRequestSessionClaims,
		AllowStandaloneAuthPaths: true,
		WrapHTTPHandler: func(appRouter http.Handler) http.Handler {
			return BuildStandaloneHandler(rt, appRouter, cfg, ports)
		},
		DomainEventHook: func(evCtx context.Context, ev events.Event) {
			if strings.TrimSpace(ev.TenantID) == "" || strings.TrimSpace(ev.EntityID) == "" {
				return
			}
			_ = ports.PublishDomainEvent(evCtx, string(ev.Type), ev.TenantID, ev.EntityID, map[string]any{
				"company_id": ev.CompanyID,
			})
		},
	})
	if err != nil {
		cleanup()
		return nil, func() {}, err
	}
	rt.app = application
	if ports.cfg.RevenueEnabled {
		startRevenueWorker(workerCtx, ports.cfg, rt, ports.Client)
	}
	return application, cleanup, nil
}
