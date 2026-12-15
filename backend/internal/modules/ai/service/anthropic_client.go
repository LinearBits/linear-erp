package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	// anthropicDefaultModel answers when ANTHROPIC_MODEL is not set.
	anthropicDefaultModel = "claude-opus-5-5"
	// anthropicThinkingHeadroom is added to the answer's token limit. Claude
	// reasons before it answers and both count against max_tokens, so the
	// limit the other providers apply to the answer alone would cut a Claude
	// answer short, or leave none at all.
	anthropicThinkingHeadroom = 4096
)

// newAnthropicSDKClient builds the Claude client over the service's own HTTP
// client (its timeout, and the transport tests replace).
func newAnthropicSDKClient(apiKey string, httpClient *http.Client) anthropic.Client {
	return anthropic.NewClient(
		// The platform resolves its own key (the environment or the secrets
		// file). Nothing else the SDK would pick up from the process
		// environment (a developer's login, a base URL, extra headers) may
		// reach a tenant's request.
		option.WithoutEnvironmentDefaults(),
		option.WithAPIKey(strings.TrimSpace(apiKey)),
		option.WithHTTPClient(httpClient),
		// One attempt per call, as for the other providers: the circuit
		// breaker counts calls, and a retry would outlive the AI deadline.
		option.WithMaxRetries(0),
	)
}

type anthropicClient struct {
	service *defaultService
}

// resolveModel is defaultModel for Claude: a requested model that is not a
// Claude model runs on the default, whatever AI_ALLOWED_MODELS lists for the
// other providers.
//
// When the operator configured a model, the built-in default is not on offer
// beside it: a deployment set to a cheaper model must not be moved to the
// dearer default by a request. AI_ALLOWED_MODELS still lists what else may
// be asked for.
func (c anthropicClient) resolveModel(requested string) string {
	requested = strings.TrimSpace(requested)
	configured := strings.TrimSpace(c.service.cfg.AnthropicModel)
	if !strings.HasPrefix(requested, "claude-") {
		requested = ""
	}
	if configured != "" && requested == anthropicDefaultModel && requested != configured {
		requested = ""
		for _, allowed := range strings.Split(os.Getenv("AI_ALLOWED_MODELS"), ",") {
			if strings.TrimSpace(allowed) == anthropicDefaultModel {
				requested = anthropicDefaultModel
			}
		}
	}
	return defaultModel(requested, configured, anthropicDefaultModel)
}

// logAPIError records why the API refused a request (its error and request
// id): the caller is told only the status, and without this a rejected schema
// could not be told from an oversized document.
func logAPIError(ctx context.Context, location string, apiErr *anthropic.Error) {
	logging.InfraEvent(ctx, slog.LevelWarn, "ai.anthropic.request_rejected",
		slog.Int("status", apiErr.StatusCode),
		slog.String("request_id", apiErr.RequestID),
		slog.String("detail", truncateForLog(apiErr.Error(), 500)),
		slog.String(logging.FieldFailureLocation, location),
	)
}

func truncateForLog(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}

// anthropicConversation is a request in the shape the Messages API takes: the
// system prompt apart from the turns.
type anthropicConversation struct {
	system   string
	messages []anthropic.BetaMessageParam
	// lastUser is the text of the last user turn, for the audit log's hash.
	lastUser string
}

// conversationOf splits chat messages into the system prompt and the turns.
// System messages, wherever they stand, are joined into the system prompt;
// "model" is the assistant; blank messages are dropped. The conversation must
// end with a user turn: Claude answers the user, it does not continue an
// assistant message.
func conversationOf(messages []types.ChatMessage) (anthropicConversation, error) {
	var out anthropicConversation
	var system []string
	lastRole := ""
	for _, msg := range messages {
		text := strings.TrimSpace(msg.Content)
		if text == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(msg.Role)) {
		case "system":
			system = append(system, text)
		case "user":
			out.messages = append(out.messages, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(text)))
			out.lastUser, lastRole = text, "user"
		case "assistant", "model":
			out.messages = append(out.messages, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{
				Content: []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(text)},
			}})
			lastRole = "assistant"
		default:
			return out, apperr.BadRequest("a chat message's role must be system, user or assistant")
		}
	}
	if lastRole != "user" {
		return out, apperr.BadRequest("the conversation must end with a user message")
	}
	out.system = strings.Join(system, "\n\n")
	return out, nil
}

// supportsEffort reports whether the model takes output_config.effort. The
// models before Claude Opus 4.5 reject it.
func supportsEffort(model string) bool {
	for _, legacy := range []string{"claude-3", "claude-sonnet-4-0", "claude-sonnet-4-5", "claude-opus-4-0", "claude-opus-4-1", "claude-haiku-4-5"} {
		if strings.HasPrefix(model, legacy) {
			return false
		}
	}
	return true
}

// supportsFallback reports whether the API can re-run a request the model
// declined on another model (server-side fallbacks).
func supportsFallback(model string) bool {
	for _, family := range []string{"claude-opus-5", "claude-sonnet-5-5", "claude-fable-5", "claude-mythos-5"} {
		if strings.HasPrefix(model, family) {
			return true
		}
	}
	return false
}

// params builds the Messages request. The request's temperature is not sent:
// the current Claude models refuse sampling parameters.
//
// Effort is low: these are in-app chat and short generation calls, where a
// quick answer matters more than deep reasoning. A request Claude's safety
// classifiers decline is re-run by the API on the model Anthropic recommends
// for that case (fallbacks "default"), unless the caller was promised the
// model it named.
func (c anthropicClient) params(model string, conv anthropicConversation, maxTokens int, requireModel bool) anthropic.BetaMessageNewParams {
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: int64(clampMaxTokens(maxTokens) + anthropicThinkingHeadroom),
		Messages:  conv.messages,
	}
	if conv.system != "" {
		params.System = []anthropic.BetaTextBlockParam{{Text: conv.system}}
	}
	if supportsEffort(model) {
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortLow}
	}
	if supportsFallback(model) && !requireModel {
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	return params
}

func (c anthropicClient) GenerateText(ctx context.Context, req types.GenerateRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.anthropicClient.GenerateText")
	defer span.End()
	conv, err := conversationOf([]types.ChatMessage{
		{Role: "system", Content: req.SystemPrompt},
		{Role: "user", Content: req.Prompt},
	})
	if err != nil {
		return nil, err
	}
	resp, err := c.send(ctx, "anthropic", "ai.service.anthropic.GenerateText",
		c.params(c.resolveModel(req.Model), conv, req.MaxTokens, false), conv.lastUser)
	if err != nil {
		observability.RecordSpanError(span, err)
	}
	return resp, err
}

func (c anthropicClient) Chat(ctx context.Context, req types.ChatRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.anthropicClient.Chat")
	defer span.End()
	conv, err := conversationOf(req.Messages)
	if err != nil {
		return nil, err
	}
	resp, err := c.send(ctx, "anthropic.chat", "ai.service.anthropic.Chat",
		c.params(c.resolveModel(req.Model), conv, req.MaxTokens, req.RequireModel), conv.lastUser)
	if err != nil {
		observability.RecordSpanError(span, err)
	}
	return resp, err
}

// send makes one Messages call under the service's deadline and circuit
// breaker and reads the answer. Only failures of the service itself (5xx, the
// network) count against the breaker; a request the API rejects does not.
func (c anthropicClient) send(ctx context.Context, auditName, location string, params anthropic.BetaMessageNewParams, prompt string) (*types.GenerateResponse, error) {
	s := c.service
	timeout := defaultAIRequestTimeout
	if s.client != nil && s.client.Timeout > 0 {
		timeout = s.client.Timeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	started := time.Now()
	var message *anthropic.BetaMessage
	var rejected *anthropic.Error
	err := s.claudeCB.Execute(reqCtx, func(callCtx context.Context) error {
		resp, callErr := s.claude.Beta.Messages.New(callCtx, params)
		if callErr != nil {
			var apiErr *anthropic.Error
			if errors.As(callErr, &apiErr) && apiErr.StatusCode < http.StatusInternalServerError {
				rejected = apiErr
				return nil
			}
			return callErr
		}
		message = resp
		return nil
	})
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			logAPIError(ctx, location, apiErr)
			return nil, classifyLLMStatus("Anthropic", apiErr.StatusCode)
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "ai.anthropic.request_failed", location, "messages_new", err)
	}
	if rejected != nil {
		logAPIError(ctx, location, rejected)
		return nil, classifyLLMStatus("Anthropic", rejected.StatusCode)
	}
	if message == nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "ai.anthropic.empty_response", location, "empty", fmt.Errorf("empty response from Anthropic"))
	}

	// What the call cost is known from here on, whatever the answer is worth:
	// a declined request and one that spent its tokens on reasoning are
	// billed like any other, so the caller records them with the error.
	prompted := int(message.Usage.InputTokens + message.Usage.CacheCreationInputTokens + message.Usage.CacheReadInputTokens)
	completed := int(message.Usage.OutputTokens)
	spent := &types.GenerateResponse{
		Model: string(message.Model), Provider: types.ProviderAnthropic,
		Usage: types.Usage{PromptTokens: prompted, CompletionTokens: completed, TotalTokens: prompted + completed},
	}

	// A declined request is a normal response: read the stop reason before
	// the content, which may be empty.
	if message.StopReason == anthropic.BetaStopReasonRefusal {
		return spent, apperr.BadRequest("the AI model declined this request").WithDetails(map[string]any{
			"reason":   "refused",
			"feature":  "ai",
			"category": string(message.StopDetails.Category),
		})
	}
	var text strings.Builder
	for _, block := range message.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	if strings.TrimSpace(text.String()) == "" {
		return spent, logging.LogInfraErrorAndReturn(ctx, "ai.anthropic.empty_response", location, "empty",
			fmt.Errorf("no text in the Anthropic response (stop reason %q)", message.StopReason))
	}
	// Model is the one that answered: another than was asked for when the
	// API re-ran a declined request on its fallback.
	result := spent
	result.Text = text.String()
	result.Truncated = message.StopReason == anthropic.BetaStopReasonMaxTokens
	logLLMAudit(ctx, auditName, prompt, result.Usage.TotalTokens, int(time.Since(started).Milliseconds()))
	return result, nil
}
