package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
)

func (s *DefaultService) GetPlatformIntegrationStatus(
	_ context.Context,
	_ struct{},
) (*types.PlatformIntegrationStatusResponse, error) {
	emailConfigured := s.emailSvc != nil && s.emailSvc.Available()
	smsConfigured := s.smsSvc != nil && s.smsSvc.Available()
	billingConfigured := strings.TrimSpace(s.cfg.StripeSecretKey) != ""
	webhooksConfigured := strings.TrimSpace(s.cfg.StripeWebhookSecret) != ""
	resp := &types.PlatformIntegrationStatusResponse{
		EmailConfigured: emailConfigured,
		SmsConfigured:   smsConfigured,
		OidcConfigured: strings.TrimSpace(s.cfg.OIDCIssuer) != "" &&
			strings.TrimSpace(s.cfg.OIDCClientID) != "" &&
			strings.TrimSpace(s.cfg.OIDCClientSecret) != "",
		AiConfigured: strings.TrimSpace(s.cfg.OpenAIAPIKey) != "" ||
			strings.TrimSpace(s.cfg.GeminiAPIKey) != "" ||
			strings.TrimSpace(s.cfg.AnthropicAPIKey) != "",
		BillingConfigured:        billingConfigured,
		StripeWebhooksConfigured: webhooksConfigured,
	}
	if !resp.EmailConfigured {
		resp.EmailMessage = "Outbound email is not configured. Configure Resend or SMTP to deliver invitations and notifications."
	}
	if !resp.OidcConfigured {
		resp.OidcMessage = "Single sign-on (OIDC) is not configured. Password login remains available."
	}
	if !resp.AiConfigured {
		resp.AiMessage = "AI insights are not configured. Set ANTHROPIC_API_KEY, GEMINI_API_KEY or OPENAI_API_KEY to enable."
	}
	if !resp.BillingConfigured {
		resp.BillingMessage = "Stripe billing is not configured. Set STRIPE_SECRET_KEY and STRIPE_WEBHOOK_SECRET to enable self-serve checkout and portal."
	} else if !resp.StripeWebhooksConfigured {
		resp.BillingMessage = "Stripe webhooks are not configured. Set STRIPE_WEBHOOK_SECRET so subscription changes sync automatically."
	}
	return resp, nil
}
