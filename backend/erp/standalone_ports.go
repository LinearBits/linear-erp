package erp

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	erphttpport "github.com/LinearBits/linear-bits/shared/erpcontract/httpport"
	"github.com/LinearBits/linear-bits/shared/serviceauth"
)

// StandalonePortsConfig configures HTTP clients used when Linear ERP runs as a
// standalone backend without sharing Core Platform's PostgreSQL pool.
type StandalonePortsConfig struct {
	CorePlatformURL  string
	ServiceJWTSecret string
	ServiceIssuer    string
	ServiceAudience  string
	HTTPClient       *http.Client
}

// StandalonePorts wires transport-agnostic HTTP clients backed by
// shared/erpcontract/httpport and shared/serviceauth.
type StandalonePorts struct {
	Client *erphttpport.Client
}

// LoadStandalonePortsConfigFromEnv reads CORE_API_URL (falling back to
// CORE_PLATFORM_URL) and INTERNAL_SERVICE_JWT_SECRET from the environment.
func LoadStandalonePortsConfigFromEnv() StandalonePortsConfig {
	coreURL := strings.TrimSpace(os.Getenv("CORE_API_URL"))
	if coreURL == "" {
		coreURL = strings.TrimSpace(os.Getenv("CORE_PLATFORM_URL"))
	}
	return StandalonePortsConfig{
		CorePlatformURL:  coreURL,
		ServiceJWTSecret: strings.TrimSpace(os.Getenv("INTERNAL_SERVICE_JWT_SECRET")),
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
	return &StandalonePorts{Client: client}, nil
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
