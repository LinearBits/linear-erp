package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/egress"
	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functionreader"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ERPAccess is how the assistant reads the ERP: as the signed-in user, through
// read-only functions.
type ERPAccess = functionreader.Reader

type defaultService struct {
	cfg    config.Config
	client *http.Client
	// claude is the Anthropic SDK client over the same HTTP client.
	claude anthropic.Client
	cb     *resilience.CircuitBreaker
	// claudeCB is Claude's own circuit breaker: an outage of one provider
	// must not refuse calls to another.
	claudeCB *resilience.CircuitBreaker
	quota    QuotaStore
	// erp is how the assistant reads the ERP for the signed-in user.
	erp ERPAccess
	// predictions gives the assistant read-only access to erp.ml_predictions.
	predictions *PredictionReader
	// files holds the uploaded files documents are read from; nil when the
	// server gave the service none.
	files storage.Storage
	now   func() time.Time
	// zone is the time zone of the caller's company, for telling the model
	// what day it is there; UTC when the service was given none.
	zone func(ctx context.Context) *time.Location
}

// Option configures the AI service.
type Option func(*defaultService)

// WithERPAccess gives the assistant its read access to the ERP. Without it
// the assistant has nothing to look up and answers nobody.
func WithERPAccess(access ERPAccess) Option {
	return func(s *defaultService) { s.erp = access.WithDefaults() }
}

// WithPredictions gives the assistant read-only access to stored ML
// predictions (erp.ml_predictions) under tenant RLS.
func WithPredictions(reader *PredictionReader) Option {
	return func(s *defaultService) { s.predictions = reader }
}

// WithCompanyZone tells the service how to find the time zone of the company
// a request is made in.
func WithCompanyZone(zone func(ctx context.Context) *time.Location) Option {
	return func(s *defaultService) {
		if zone != nil {
			s.zone = zone
		}
	}
}

// today is the current moment on the calendar of the caller's company: the
// day the ERP's own reports call today.
func (s *defaultService) today(ctx context.Context) time.Time {
	loc := s.zone(ctx)
	if loc == nil {
		loc = time.UTC
	}
	return s.now().In(loc)
}

// llmBreakerMaxFailures is the number of consecutive LLM API failures that
// cause the circuit to open. A lower threshold than the webhook breaker is
// appropriate because LLM calls are more expensive (latency + cost) and a
// sustained outage will rapidly exhaust the handler goroutine pool.
const (
	llmBreakerMaxFailures      = 5
	llmBreakerResetTimeout     = 30 * time.Second
	llmBreakerHalfOpenMaxCalls = 1
)

// NewService returns the AI service. Every provider call runs under the
// calling tenant's monthly AI budget kept in quota.
func NewService(cfg config.Config, quota QuotaStore, opts ...Option) types.Service {
	httpClient := egress.NewClient(egress.Options{
		Name:    "erp_ai",
		Timeout: time.Duration(cfg.AITimeoutSeconds) * time.Second,
	})
	svc := &defaultService{
		erp:    ERPAccess{}.WithDefaults(),
		now:    time.Now,
		zone:   func(context.Context) *time.Location { return time.UTC },
		cfg:    cfg,
		quota:  quota,
		client: httpClient,
		claude: newAnthropicSDKClient(cfg.AnthropicAPIKey, httpClient),
		cb: resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
			Name:             "ai:llm",
			MaxFailures:      llmBreakerMaxFailures,
			ResetTimeout:     llmBreakerResetTimeout,
			HalfOpenMaxCalls: llmBreakerHalfOpenMaxCalls,
		}),
		claudeCB: resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
			Name:             "ai:claude",
			MaxFailures:      llmBreakerMaxFailures,
			ResetTimeout:     llmBreakerResetTimeout,
			HalfOpenMaxCalls: llmBreakerHalfOpenMaxCalls,
		}),
	}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

func (s *defaultService) GetProvider(context.Context) string {
	return s.effectiveProvider()
}

// effectiveProvider picks the platform's LLM backend: the one AI_PROVIDER
// names when its key is set, otherwise the first of Gemini, OpenAI and Claude
// whose key is set ("" when none is). Claude comes last in that order on
// purpose: the Anthropic key is shared with other parts of the platform, so
// its presence alone must not move a deployment off the provider it runs on.
// Set AI_PROVIDER=anthropic to run on Claude by default.
func (s *defaultService) effectiveProvider() string {
	keys := []struct{ provider, key string }{
		{types.ProviderGemini, s.cfg.GeminiAPIKey},
		{types.ProviderOpenAI, s.cfg.OpenAIAPIKey},
		{types.ProviderAnthropic, s.cfg.AnthropicAPIKey},
	}
	for _, k := range keys {
		if k.provider == s.cfg.AIProvider && strings.TrimSpace(k.key) != "" {
			return k.provider
		}
	}
	for _, k := range keys {
		if strings.TrimSpace(k.key) != "" {
			return k.provider
		}
	}
	return ""
}

func (s *defaultService) GenerateText(ctx context.Context, req types.GenerateRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.defaultService.GenerateText")
	defer span.End()

	provider := req.Provider
	if provider == "" {
		provider = s.effectiveProvider()
	}

	client, err := s.llmClientForProvider(provider)
	if err != nil {
		return nil, err
	}
	var resp *types.GenerateResponse
	err = s.metered(ctx, func() (int, error) {
		var callErr error
		resp, callErr = client.GenerateText(ctx, req)
		if resp == nil {
			return 0, callErr
		}
		return resp.Usage.TotalTokens, callErr
	})
	if err != nil {
		// A failed call's response carried only what it cost.
		return nil, err
	}
	return resp, nil
}

func (s *defaultService) GenerateSimple(
	ctx context.Context,
	prompt, systemPrompt, model string,
) (string, string, string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.defaultService.GenerateSimple")
	defer span.End()
	resp, err := s.GenerateText(ctx, types.GenerateRequest{
		Prompt:       prompt,
		SystemPrompt: systemPrompt,
		Model:        model,
	})
	if err != nil {
		return "", "", "", err
	}
	return resp.Text, resp.Model, resp.Provider, nil
}

func normalizeChatMessages(messages []types.ChatMessage) ([]types.ChatMessage, error) {
	if len(messages) == 0 {
		return nil, apperr.BadRequest("chat messages are required")
	}
	if len(messages) > assistantMaxMessages {
		return nil, apperr.BadRequest(fmt.Sprintf("a conversation holds at most %d messages; start a new one", assistantMaxMessages))
	}
	cleaned := make([]types.ChatMessage, 0, len(messages))
	nonSystem := 0
	for _, msg := range messages {
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		switch role {
		case "system", "user", "assistant", "model":
		default:
			return nil, apperr.BadRequest("a chat message's role must be system, user, assistant or model")
		}
		text := strings.TrimSpace(msg.Content)
		if text == "" {
			continue
		}
		if role != "system" {
			nonSystem++
		}
		cleaned = append(cleaned, types.ChatMessage{Role: role, Content: text})
	}
	if nonSystem == 0 {
		return nil, apperr.BadRequest("chat messages require at least one user or assistant message")
	}
	return cleaned, nil
}

func (s *defaultService) Chat(ctx context.Context, req types.ChatRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.defaultService.Chat")
	defer span.End()

	messages, err := normalizeChatMessages(req.Messages)
	if err != nil {
		return nil, err
	}
	req.Messages = messages

	provider := req.Provider
	if provider == "" {
		provider = s.effectiveProvider()
	}

	client, err := s.llmClientForProvider(provider)
	if err != nil {
		return nil, err
	}
	var resp *types.GenerateResponse
	err = s.metered(ctx, func() (int, error) {
		var callErr error
		resp, callErr = client.Chat(ctx, req)
		if resp == nil {
			return 0, callErr
		}
		return resp.Usage.TotalTokens, callErr
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

var _ plugincaps.AITextPort = (*defaultService)(nil)

// Generate is the text call other modules make when they need message roles,
// a specific model, an output limit or token usage (plugincaps.AITextPort).
// With RequireModel set it refuses a model the platform does not enable
// before any provider call is made, so the caller is never answered by a
// different model than the one it asked for.
func (s *defaultService) Generate(ctx context.Context, req plugincaps.AITextRequest) (plugincaps.AITextResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.defaultService.Generate")
	defer span.End()

	provider := s.effectiveProvider()
	client, err := s.llmClientForProvider(provider)
	if err != nil {
		return plugincaps.AITextResponse{}, err
	}
	requested := strings.TrimSpace(req.Model)
	if req.RequireModel && requested != "" && client.resolveModel(requested) != requested {
		return plugincaps.AITextResponse{}, apperr.BadRequest(fmt.Sprintf(
			"AI model %q is not enabled on this platform (provider %s, default model %s)",
			requested, provider, client.resolveModel(""),
		)).WithDetails(map[string]any{
			"reason":        "model_not_enabled",
			"feature":       "ai",
			"model":         requested,
			"provider":      provider,
			"default_model": client.resolveModel(""),
		})
	}

	messages := make([]types.ChatMessage, len(req.Messages))
	for i, message := range req.Messages {
		messages[i] = types.ChatMessage{Role: message.Role, Content: message.Content}
	}
	resp, err := s.Chat(ctx, types.ChatRequest{
		Messages:     messages,
		Model:        requested,
		Provider:     provider,
		MaxTokens:    req.MaxTokens,
		Temperature:  req.Temperature,
		RequireModel: req.RequireModel && requested != "",
	})
	if err != nil {
		return plugincaps.AITextResponse{}, err
	}
	return plugincaps.AITextResponse{
		Text:             resp.Text,
		Model:            resp.Model,
		Provider:         resp.Provider,
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
		TotalTokens:      resp.Usage.TotalTokens,
	}, nil
}

// logLLMAudit emits a structured audit log entry for LLM API calls.
// promptHash is the first 8 hex characters of sha256(prompt) so the prompt
// itself is never logged while still allowing correlation of repeated calls.
func logLLMAudit(ctx context.Context, provider, prompt string, tokensUsed, latencyMs int) {
	scope := tenant.FromContext(ctx)
	h := sha256.Sum256([]byte(prompt))
	promptHash := fmt.Sprintf("%x", h[:4]) // 8 hex chars = 4 bytes
	logging.DomainEvent(
		ctx,
		"ai.chat",
		slog.String(logging.FieldModule, "ai"),
		slog.String(logging.FieldOperation, "chat"),
		slog.String("provider", provider),
		slog.String("tenant_id", scope.TenantID),
		slog.String("user_id", scope.UserID),
		slog.String("prompt_hash", promptHash),
		slog.Int("tokens_used", tokensUsed),
		slog.Int("latency_ms", latencyMs),
	)
}
