package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
)

func TestGetPlatformIntegrationStatusUsesRuntimeEmailAvailability(t *testing.T) {
	tests := []struct {
		name       string
		emailSvc   *platformemail.Service
		configured bool
	}{
		{
			name: "resend",
			emailSvc: platformemail.NewService(platformemail.NewDeliverer(platformemail.Config{
				ResendAPIKey: "re_test",
				From:         "noreply@example.com",
			})),
			configured: true,
		},
		{
			name: "smtp",
			emailSvc: platformemail.NewService(platformemail.NewDeliverer(platformemail.Config{
				Host: "smtp.example.com",
				From: "noreply@example.com",
			})),
			configured: true,
		},
		{
			name:       "unconfigured",
			emailSvc:   platformemail.NewService(platformemail.NewDeliverer(platformemail.Config{})),
			configured: false,
		},
		{
			name:       "missing service",
			emailSvc:   nil,
			configured: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &DefaultService{emailSvc: tt.emailSvc}
			got, err := svc.GetPlatformIntegrationStatus(context.Background(), struct{}{})
			if err != nil {
				t.Fatal(err)
			}
			if got.EmailConfigured != tt.configured {
				t.Fatalf("EmailConfigured = %v, want %v", got.EmailConfigured, tt.configured)
			}
			if tt.configured && got.EmailMessage != "" {
				t.Fatalf("configured email message = %q, want empty", got.EmailMessage)
			}
			if !tt.configured && (!strings.Contains(got.EmailMessage, "Resend") || !strings.Contains(got.EmailMessage, "SMTP")) {
				t.Fatalf("unconfigured email message = %q, want provider-neutral setup guidance", got.EmailMessage)
			}
		})
	}
}

func TestGetPlatformIntegrationStatusUsesCompleteRuntimeSMSConfiguration(t *testing.T) {
	tests := []struct {
		name       string
		cfg        sms.Config
		configured bool
	}{
		{
			name: "complete",
			cfg: sms.Config{
				AccountSID: "AC_test",
				AuthToken:  "token",
				FromNumber: "+15555550100",
			},
			configured: true,
		},
		{name: "sid only", cfg: sms.Config{AccountSID: "AC_test"}},
		{name: "missing token", cfg: sms.Config{AccountSID: "AC_test", FromNumber: "+15555550100"}},
		{name: "missing from number", cfg: sms.Config{AccountSID: "AC_test", AuthToken: "token"}},
		{name: "empty service", cfg: sms.Config{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &DefaultService{smsSvc: sms.NewService(tt.cfg, nil)}
			got, err := svc.GetPlatformIntegrationStatus(context.Background(), struct{}{})
			if err != nil {
				t.Fatal(err)
			}
			if got.SmsConfigured != tt.configured {
				t.Fatalf("SmsConfigured = %v, want %v", got.SmsConfigured, tt.configured)
			}
		})
	}

	svc := &DefaultService{}
	got, err := svc.GetPlatformIntegrationStatus(context.Background(), struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if got.SmsConfigured {
		t.Fatal("nil SMS service must not be reported as configured")
	}
}

func TestGetPlatformIntegrationStatusRecognizesEitherAIRuntimeProvider(t *testing.T) {
	for _, tt := range []struct {
		name       string
		cfg        config.Config
		configured bool
	}{
		{name: "openai", cfg: config.Config{OpenAIAPIKey: "openai-key"}, configured: true},
		{name: "gemini", cfg: config.Config{GeminiAPIKey: "gemini-key"}, configured: true},
		{name: "whitespace", cfg: config.Config{OpenAIAPIKey: "  ", GeminiAPIKey: "\t"}},
		{name: "missing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &DefaultService{cfg: tt.cfg}
			got, err := svc.GetPlatformIntegrationStatus(context.Background(), struct{}{})
			if err != nil {
				t.Fatal(err)
			}
			if got.AiConfigured != tt.configured {
				t.Fatalf("AiConfigured = %v, want %v", got.AiConfigured, tt.configured)
			}
		})
	}
}

func TestGetPlatformIntegrationStatusRequiresCompleteOIDCConfiguration(t *testing.T) {
	for _, tt := range []struct {
		name       string
		cfg        config.Config
		configured bool
	}{
		{
			name: "complete",
			cfg: config.Config{
				OIDCIssuer:       "https://identity.example.com",
				OIDCClientID:     "client-id",
				OIDCClientSecret: "client-secret",
			},
			configured: true,
		},
		{name: "missing secret", cfg: config.Config{OIDCIssuer: "https://identity.example.com", OIDCClientID: "client-id"}},
		{name: "missing client id", cfg: config.Config{OIDCIssuer: "https://identity.example.com", OIDCClientSecret: "client-secret"}},
		{name: "missing issuer", cfg: config.Config{OIDCClientID: "client-id", OIDCClientSecret: "client-secret"}},
		{name: "missing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &DefaultService{cfg: tt.cfg}
			got, err := svc.GetPlatformIntegrationStatus(context.Background(), struct{}{})
			if err != nil {
				t.Fatal(err)
			}
			if got.OidcConfigured != tt.configured {
				t.Fatalf("OidcConfigured = %v, want %v", got.OidcConfigured, tt.configured)
			}
			if tt.configured && got.OidcMessage != "" {
				t.Fatalf("configured OIDC message = %q, want empty", got.OidcMessage)
			}
		})
	}
}
