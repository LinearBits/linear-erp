package http

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

type IntegrationsHandler struct {
	cfg          platformcfg.Config
	rdb          *redis.Client
	emailSvc     integrationEmailService
	twilioCB     *resilience.CircuitBreaker
	twilioClient *http.Client
	ai           plugincaps.AIPort
	authz        plugincaps.AuthorizationPort
}

type integrationEmailService interface {
	Available() bool
	SendRaw(ctx context.Context, to, subject, htmlBody string) error
}

func (h *IntegrationsHandler) WithEmailService(emailSvc integrationEmailService) *IntegrationsHandler {
	h.emailSvc = emailSvc
	return h
}

// NewIntegrationsHandler builds the handler with optional Redis for
// per-user integration rate limits. ai serves the LLM and image endpoints and
// authz gates every endpoint; both are required.
func NewIntegrationsHandler(
	cfg platformcfg.Config,
	rdb *redis.Client,
	ai plugincaps.AIPort,
	authz plugincaps.AuthorizationPort,
) *IntegrationsHandler {
	if ai == nil || authz == nil {
		panic("http: NewIntegrationsHandler requires an AI port and an authorizer")
	}
	return &IntegrationsHandler{
		cfg:          cfg,
		rdb:          rdb,
		ai:           ai,
		authz:        authz,
		twilioCB:     newIntegrationCB("twilio"),
		twilioClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func newIntegrationCB(name string) *resilience.CircuitBreaker {
	return resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             name,
		MaxFailures:      5,
		ResetTimeout:     60 * time.Second,
		HalfOpenMaxCalls: 1,
	})
}

func (h *IntegrationsHandler) Routes() http.Handler {
	r := chi.NewRouter()
	// Every endpoint takes a JSON object. Without this a body labelled
	// multipart/form-data gets the 100 MB upload limit and is decoded whole.
	r.Use(platformhttp.RequireJSONContentType)

	rlLLM := ratelimit.IntegrationUserRateLimitMiddleware(h.rdb, 30, time.Minute, "llm")
	rlImage := ratelimit.IntegrationUserRateLimitMiddleware(h.rdb, 20, time.Minute, "image")
	rlEmail := ratelimit.IntegrationUserRateLimitMiddleware(h.rdb, 120, time.Minute, "email")
	rlSMS := ratelimit.IntegrationUserRateLimitMiddleware(h.rdb, 60, time.Minute, "sms")

	authz := h.authz
	r.With(rlLLM, RequireIntegrationCapability(func(ctx context.Context) bool { return allowIntegrationLLM(ctx, authz) }), platformhttp.AIRouteTimeout).
		Post("/InvokeLLM", h.handleInvokeLLM)
	r.With(rlImage, RequireIntegrationCapability(func(ctx context.Context) bool { return allowIntegrationGenerateImage(ctx, authz) }), platformhttp.AIRouteTimeout).
		Post("/GenerateImage", h.handleGenerateImage)
	r.With(rlEmail, RequireIntegrationCapability(func(ctx context.Context) bool { return allowIntegrationMessaging(ctx, authz) })).
		Post("/SendEmail", h.handleSendEmail)
	r.With(rlSMS, RequireIntegrationCapability(func(ctx context.Context) bool { return allowIntegrationMessaging(ctx, authz) })).
		Post("/SendSMS", h.handleSendSMS)
	return r
}
