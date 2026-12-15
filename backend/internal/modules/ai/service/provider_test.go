package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestProviderMissingIsNotConfigured(t *testing.T) {
	svc := NewService(config.Config{}, &fakeQuota{})

	tests := []struct {
		name string
		call func(context.Context) error
	}{
		{
			name: "GenerateText",
			call: func(ctx context.Context) error {
				_, err := svc.GenerateText(ctx, types.GenerateRequest{Prompt: "hello"})
				return err
			},
		},
		{
			name: "Chat",
			call: func(ctx context.Context) error {
				_, err := svc.Chat(ctx, types.ChatRequest{
					Messages: []types.ChatMessage{{Role: "user", Content: "hi"}},
				})
				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call(context.Background())
			if err == nil {
				t.Fatal("expected structured error when provider missing")
			}
			var app *apperr.AppError
			if !errors.As(err, &app) {
				t.Fatalf("expected AppError, got %T: %v", err, err)
			}
			if app.Code == "" || app.ErrorCode == 0 || app.Message == "" {
				t.Fatalf("incomplete structured error: %+v", app)
			}
			// Missing optional LLM keys is configuration (400), not an infra outage.
			if app.Status != http.StatusBadRequest {
				t.Fatalf("status=%d want %d", app.Status, http.StatusBadRequest)
			}
			if !isAINotConfigured(err) {
				t.Fatalf("expected not_configured AI details, got %+v", app.Details)
			}
		})
	}
}

// A caller can name the provider; one whose platform key is not set is
// refused before any request leaves the server.
func TestNamedProviderWithoutKeyMakesNoCall(t *testing.T) {
	svc := NewService(config.Config{GeminiAPIKey: "gemini-key"}, &fakeQuota{}).(*defaultService)
	calls := 0
	svc.client.Transport = openAIStub(&calls)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "00000000-0000-0000-0000-000000000001"})

	_, err := svc.Chat(ctx, types.ChatRequest{
		Provider: types.ProviderOpenAI,
		Messages: []types.ChatMessage{{Role: "user", Content: "hi"}},
	})
	if !isAINotConfigured(err) {
		t.Fatalf("err = %v, want not configured", err)
	}
	if calls != 0 {
		t.Fatalf("%d provider calls, want none", calls)
	}
}
