package service

import (
	"context"
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type llmClient interface {
	GenerateText(ctx context.Context, req types.GenerateRequest) (*types.GenerateResponse, error)
	Chat(ctx context.Context, req types.ChatRequest) (*types.GenerateResponse, error)
	// resolveModel returns the model a request for requested runs on: the
	// requested model when the platform enables it, otherwise the default.
	resolveModel(requested string) string
}

// llmClientForProvider is the client for a provider whose platform key is
// set. A caller may name the provider, so a provider without a key is refused
// here rather than called with an empty key.
func (s *defaultService) llmClientForProvider(provider string) (llmClient, error) {
	switch {
	case provider == types.ProviderGemini && strings.TrimSpace(s.cfg.GeminiAPIKey) != "":
		return geminiClient{service: s}, nil
	case provider == types.ProviderOpenAI && strings.TrimSpace(s.cfg.OpenAIAPIKey) != "":
		return openAIClient{service: s}, nil
	case provider == types.ProviderAnthropic && strings.TrimSpace(s.cfg.AnthropicAPIKey) != "":
		return anthropicClient{service: s}, nil
	default:
		// Missing optional LLM keys is configuration, not an infra outage — return
		// 400 so dispatch/request logs stay WARN/client instead of ERROR/infra.
		return nil, apperr.BadRequest("no AI provider configured; set ANTHROPIC_API_KEY, GEMINI_API_KEY or OPENAI_API_KEY").WithDetails(map[string]any{
			"reason":   "not_configured",
			"feature":  "ai",
			"required": []string{"ANTHROPIC_API_KEY", "GEMINI_API_KEY", "OPENAI_API_KEY"},
		})
	}
}

// defaultModel picks the model for a call. Callers may only select the
// configured model, the built-in fallback, or a model listed in
// AI_ALLOWED_MODELS (comma-separated); anything else runs on the default so a
// user cannot switch the platform key to an arbitrarily expensive model (or
// inject a path segment into the provider URL).
func defaultModel(requested, configured, fallback string) string {
	def := configured
	if def == "" {
		def = fallback
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return def
	}
	if requested == def || requested == fallback {
		return requested
	}
	for _, m := range strings.Split(os.Getenv("AI_ALLOWED_MODELS"), ",") {
		if strings.TrimSpace(m) == requested {
			return requested
		}
	}
	return def
}

const (
	// defaultMaxOutputTokens bounds a response when the caller sets no limit.
	defaultMaxOutputTokens = 1024
	// maxOutputTokensCap is the most output a single call may request.
	maxOutputTokensCap = 4096
)

func clampMaxTokens(requested int) int {
	if requested <= 0 {
		return defaultMaxOutputTokens
	}
	return min(requested, maxOutputTokensCap)
}

// clampTemperature returns the temperature to send, or false to leave the
// provider default (callers that set none, or reasoning models that reject it).
func clampTemperature(t float32) (float32, bool) {
	if t <= 0 {
		return 0, false
	}
	return min(t, 2), true
}

func lastUserMessage(messages []types.ChatMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			return messages[i].Content
		}
	}
	return ""
}
