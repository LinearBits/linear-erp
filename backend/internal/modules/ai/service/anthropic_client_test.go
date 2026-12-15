package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// claudeCall is what the stubbed Messages API received.
type claudeCall struct {
	method, host, path string
	header             http.Header
	body               map[string]any
}

const claudeAnswer = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5",
	"content":[{"type":"thinking","thinking":"","signature":"sig"},{"type":"text","text":"Three invoices are overdue."}],
	"stop_reason":"end_turn","stop_sequence":null,
	"usage":{"input_tokens":12,"output_tokens":30,"cache_creation_input_tokens":3,"cache_read_input_tokens":5}}`

// claudeStub answers every Messages call with status and body and records
// the calls.
func claudeStub(t *testing.T, calls *[]claudeCall, status int, body string) mockRoundTripper {
	t.Helper()
	return mockRoundTripper(func(req *http.Request) (*http.Response, error) {
		call := claudeCall{method: req.Method, host: req.URL.Host, path: req.URL.Path, header: req.Header.Clone()}
		if req.Body != nil {
			raw, _ := io.ReadAll(req.Body)
			if err := json.Unmarshal(raw, &call.body); err != nil {
				t.Errorf("request body is not JSON: %v\n%s", err, raw)
			}
		}
		*calls = append(*calls, call)
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader([]byte(body))),
			Request:    req,
		}, nil
	})
}

func claudeService(t *testing.T, cfg config.Config, status int, body string) (*defaultService, *fakeQuota, *[]claudeCall) {
	t.Helper()
	quota := &fakeQuota{}
	svc := NewService(cfg, quota).(*defaultService)
	calls := &[]claudeCall{}
	svc.client.Transport = claudeStub(t, calls, status, body)
	return svc, quota, calls
}

func tenantCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "00000000-0000-0000-0000-000000000001"})
}

func roles(t *testing.T, body map[string]any) []string {
	t.Helper()
	messages, _ := body["messages"].([]any)
	out := make([]string, 0, len(messages))
	for _, raw := range messages {
		m, _ := raw.(map[string]any)
		out = append(out, m["role"].(string))
	}
	return out
}

func TestAnthropicChat_SendsTheConversationAndReadsTheAnswer(t *testing.T) {
	// Whatever else is in the process environment stays out of the request.
	t.Setenv("ANTHROPIC_BASE_URL", "https://elsewhere.example")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "someone-elses-login")
	svc, quota, calls := claudeService(t, config.Config{AnthropicAPIKey: " sk-test "}, http.StatusOK, claudeAnswer)

	resp, err := svc.Chat(tenantCtx(), types.ChatRequest{
		Messages: []types.ChatMessage{
			{Role: "system", Content: "You are the ERP's assistant."},
			{Role: "user", Content: "hi"},
			{Role: "model", Content: "Hello."},
			{Role: "system", Content: "Answer briefly."},
			{Role: "assistant", Content: "   "},
			{Role: "user", Content: "What is overdue?"},
		},
		Temperature: 0.7,
		MaxTokens:   500,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "Three invoices are overdue." || resp.Provider != types.ProviderAnthropic || resp.Model != "claude-opus-5-5" {
		t.Fatalf("response = %+v", resp)
	}
	// Cached and uncached input both count as prompt tokens.
	if resp.Usage != (types.Usage{PromptTokens: 20, CompletionTokens: 30, TotalTokens: 50}) || quota.calls != 1 || quota.tokens != 50 {
		t.Fatalf("usage = %+v, quota %d calls %d tokens", resp.Usage, quota.calls, quota.tokens)
	}

	if len(*calls) != 1 {
		t.Fatalf("%d calls to the API, want one (no retries)", len(*calls))
	}
	call := (*calls)[0]
	if call.method != http.MethodPost || call.host != "api.anthropic.com" || call.path != "/v1/messages" {
		t.Fatalf("called %s %s%s", call.method, call.host, call.path)
	}
	// The configured key, trimmed, is the only credential on the request.
	if call.header.Get("Authorization") != "Bearer sk-test" || call.header.Get("X-Api-Key") != "" {
		t.Fatalf("credentials sent: authorization %q, x-api-key %q", call.header.Get("Authorization"), call.header.Get("X-Api-Key"))
	}
	if !strings.Contains(call.header.Get("Anthropic-Beta"), "server-side-fallback-2026-07-01") {
		t.Fatalf("anthropic-beta = %q", call.header.Get("Anthropic-Beta"))
	}
	body := call.body
	if body["model"] != "claude-opus-5-5" || body["max_tokens"] != float64(500+anthropicThinkingHeadroom) || body["fallbacks"] != "default" {
		t.Fatalf("model %v, max_tokens %v, fallbacks %v", body["model"], body["max_tokens"], body["fallbacks"])
	}
	if cfg, _ := body["output_config"].(map[string]any); cfg["effort"] != "low" {
		t.Fatalf("output_config = %v", body["output_config"])
	}
	// The current Claude models refuse sampling parameters and a thinking switch.
	for _, absent := range []string{"temperature", "top_p", "thinking"} {
		if _, sent := body[absent]; sent {
			t.Fatalf("%s must not be sent: %v", absent, body[absent])
		}
	}
	system, _ := body["system"].([]any)
	if len(system) != 1 || system[0].(map[string]any)["text"] != "You are the ERP's assistant.\n\nAnswer briefly." {
		t.Fatalf("system = %v", body["system"])
	}
	// The blank assistant message is dropped; "model" is the assistant.
	if got := strings.Join(roles(t, body), ","); got != "user,assistant,user" {
		t.Fatalf("roles = %s", got)
	}
}

func TestAnthropicGenerateText_SendsTheSystemPromptApart(t *testing.T) {
	svc, _, calls := claudeService(t, config.Config{AnthropicAPIKey: "k", AnthropicModel: "claude-sonnet-5-5"}, http.StatusOK, claudeAnswer)
	text, model, provider, err := svc.GenerateSimple(tenantCtx(), "Summarise this order.", "Be brief.", "gpt-4o")
	if err != nil || text == "" || provider != types.ProviderAnthropic || model != "claude-opus-5-5" {
		t.Fatalf("generate = %q %q %q, %v", text, model, provider, err)
	}
	body := (*calls)[0].body
	// A model of another provider runs on the configured Claude model; the
	// answer reports the model that served it.
	if body["model"] != "claude-sonnet-5-5" || body["max_tokens"] != float64(defaultMaxOutputTokens+anthropicThinkingHeadroom) {
		t.Fatalf("model %v, max_tokens %v", body["model"], body["max_tokens"])
	}
	if got := strings.Join(roles(t, body), ","); got != "user" {
		t.Fatalf("roles = %s", got)
	}
	if system, _ := body["system"].([]any); len(system) != 1 {
		t.Fatalf("system = %v", body["system"])
	}
	// Without a system prompt none is sent.
	if _, _, _, err := svc.GenerateSimple(tenantCtx(), "Hello", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, sent := (*calls)[1].body["system"]; sent {
		t.Fatalf("empty system prompt was sent: %v", (*calls)[1].body["system"])
	}
}

// A caller promised the model it named is never handed to another one, and a
// model the API cannot re-run elsewhere is not asked to.
func TestAnthropicFallbackOnlyWhereItHolds(t *testing.T) {
	t.Setenv("AI_ALLOWED_MODELS", "claude-haiku-4-5, claude-haiku-5-5")
	svc, _, calls := claudeService(t, config.Config{AnthropicAPIKey: "k"}, http.StatusOK, claudeAnswer)
	ask := []plugincaps.AIMessage{{Role: "user", Content: "hi"}}

	if _, err := svc.Generate(tenantCtx(), plugincaps.AITextRequest{Messages: ask, Model: "claude-opus-5-5", RequireModel: true}); err != nil {
		t.Fatal(err)
	}
	required := (*calls)[0]
	if _, sent := required.body["fallbacks"]; sent || required.header.Get("Anthropic-Beta") != "" {
		t.Fatalf("a required model was sent with fallbacks %v, beta %q", required.body["fallbacks"], required.header.Get("Anthropic-Beta"))
	}

	if _, err := svc.Generate(tenantCtx(), plugincaps.AITextRequest{Messages: ask, Model: "claude-opus-5-5"}); err != nil {
		t.Fatal(err)
	}
	if (*calls)[1].body["fallbacks"] != "default" {
		t.Fatalf("fallbacks = %v, want default when the model was only preferred", (*calls)[1].body["fallbacks"])
	}

	// Claude Haiku 5.5 has no fallback; Claude Haiku 4.5 takes no effort either.
	for i, model := range []string{"claude-haiku-5-5", "claude-haiku-4-5"} {
		if _, err := svc.Chat(tenantCtx(), types.ChatRequest{Model: model, Messages: []types.ChatMessage{{Role: "user", Content: "hi"}}}); err != nil {
			t.Fatal(err)
		}
		body := (*calls)[2+i].body
		if body["model"] != model {
			t.Fatalf("model = %v, want the allowed %s", body["model"], model)
		}
		if _, sent := body["fallbacks"]; sent {
			t.Fatalf("%s was sent with fallbacks", model)
		}
		_, effort := body["output_config"]
		if effort != (model == "claude-haiku-5-5") {
			t.Fatalf("%s output_config sent = %v", model, effort)
		}
	}
}

func TestAnthropicReportsTheModelThatAnswered(t *testing.T) {
	served := strings.Replace(claudeAnswer, `"model":"claude-opus-5-5"`, `"model":"claude-opus-4-8"`, 1)
	svc, _, _ := claudeService(t, config.Config{AnthropicAPIKey: "k"}, http.StatusOK, served)
	resp, err := svc.Chat(tenantCtx(), types.ChatRequest{Messages: []types.ChatMessage{{Role: "user", Content: "hi"}}})
	if err != nil || resp.Model != "claude-opus-4-8" {
		t.Fatalf("model = %v, %v; want the fallback model that served the answer", resp, err)
	}
}

func TestAnthropicRefusalIsNotAnAnswer(t *testing.T) {
	refused := `{"id":"msg_2","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],
		"stop_reason":"refusal","stop_details":{"type":"refusal","category":"cyber","explanation":null},
		"usage":{"input_tokens":9,"output_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
	svc, quota, _ := claudeService(t, config.Config{AnthropicAPIKey: "k"}, http.StatusOK, refused)
	resp, err := svc.Chat(tenantCtx(), types.ChatRequest{Messages: []types.ChatMessage{{Role: "user", Content: "hi"}}})
	if apperr.HTTPStatus(err) != http.StatusBadRequest || resp != nil {
		t.Fatalf("resp = %+v, err = %v; want a 400 and no answer", resp, err)
	}
	var app *apperr.AppError
	if !errors.As(err, &app) {
		t.Fatalf("err = %T", err)
	}
	details, _ := app.Details.(map[string]any)
	if details["reason"] != "refused" || details["category"] != "cyber" || details["feature"] != "ai" {
		t.Fatalf("details = %v", app.Details)
	}
	// No answer, but the provider bills the tokens of a declined request.
	if quota.calls != 1 || quota.tokens != 9 {
		t.Fatalf("recorded %d calls and %d tokens, want the 9 tokens the refusal cost", quota.calls, quota.tokens)
	}

	// An answer with no text (the limit spent on reasoning) is not passed off as empty text.
	empty := `{"id":"msg_3","type":"message","role":"assistant","model":"claude-opus-5-5",
		"content":[{"type":"thinking","thinking":"","signature":"s"}],"stop_reason":"max_tokens",
		"usage":{"input_tokens":9,"output_tokens":40,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
	svc, _, _ = claudeService(t, config.Config{AnthropicAPIKey: "k"}, http.StatusOK, empty)
	if _, err := svc.Chat(tenantCtx(), types.ChatRequest{Messages: []types.ChatMessage{{Role: "user", Content: "hi"}}}); err == nil {
		t.Fatal("an answer without text must be an error")
	}
}

func TestAnthropicErrorsMapLikeTheOtherProviders(t *testing.T) {
	apiError := func(kind string) string {
		return `{"type":"error","error":{"type":"` + kind + `","message":"m"},"request_id":"req_1"}`
	}
	cases := []struct {
		name          string
		status        int
		kind          string
		wantStatus    int
		wantCalls     int
		breakerFailed bool
	}{
		{"a bad request", http.StatusBadRequest, "invalid_request_error", http.StatusBadRequest, 1, false},
		// The platform's key was refused, not the caller's session.
		{"a refused key", http.StatusUnauthorized, "authentication_error", http.StatusServiceUnavailable, 1, false},
		{"a rate limit", http.StatusTooManyRequests, "rate_limit_error", http.StatusTooManyRequests, 1, false},
		{"an outage", http.StatusInternalServerError, "api_error", http.StatusInternalServerError, 1, true},
		{"overloaded", 529, "overloaded_error", http.StatusInternalServerError, 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, quota, calls := claudeService(t, config.Config{AnthropicAPIKey: "k"}, tc.status, apiError(tc.kind))
			_, err := svc.Chat(tenantCtx(), types.ChatRequest{Messages: []types.ChatMessage{{Role: "user", Content: "hi"}}})
			if got := apperr.HTTPStatus(err); got != tc.wantStatus {
				t.Fatalf("status = %d (%v), want %d", got, err, tc.wantStatus)
			}
			if len(*calls) != tc.wantCalls || quota.calls != 0 {
				t.Fatalf("%d API calls (want %d, no retry), %d recorded", len(*calls), tc.wantCalls, quota.calls)
			}
		})
	}

	// Only the service's own failures open the breaker: after five outages the
	// sixth call is not sent; five rejected requests leave it closed.
	svc, _, calls := claudeService(t, config.Config{AnthropicAPIKey: "k"}, http.StatusInternalServerError, apiError("api_error"))
	ask := types.ChatRequest{Messages: []types.ChatMessage{{Role: "user", Content: "hi"}}}
	for i := 0; i < llmBreakerMaxFailures+1; i++ {
		_, _ = svc.Chat(tenantCtx(), ask)
	}
	if len(*calls) != llmBreakerMaxFailures {
		t.Fatalf("%d calls reached the API, want %d before the breaker opened", len(*calls), llmBreakerMaxFailures)
	}
	svc, _, calls = claudeService(t, config.Config{AnthropicAPIKey: "k"}, http.StatusBadRequest, apiError("invalid_request_error"))
	for i := 0; i < llmBreakerMaxFailures+1; i++ {
		_, _ = svc.Chat(tenantCtx(), ask)
	}
	if len(*calls) != llmBreakerMaxFailures+1 {
		t.Fatalf("%d calls reached the API, want all %d: a rejected request is not an outage", len(*calls), llmBreakerMaxFailures+1)
	}
}

func TestConversationOf(t *testing.T) {
	for name, messages := range map[string][]types.ChatMessage{
		"no messages":             nil,
		"only a system prompt":    {{Role: "system", Content: "be brief"}},
		"ends with the assistant": {{Role: "user", Content: "hi"}, {Role: "assistant", Content: "hello"}},
		"an unknown role":         {{Role: "tool", Content: "x"}, {Role: "user", Content: "hi"}},
		"a blank question":        {{Role: "user", Content: "  "}},
	} {
		if _, err := conversationOf(messages); apperr.HTTPStatus(err) != http.StatusBadRequest {
			t.Errorf("%s: err = %v, want a 400", name, err)
		}
	}
	conv, err := conversationOf([]types.ChatMessage{
		{Role: " User ", Content: "first"}, {Role: "user", Content: " second "},
	})
	if err != nil || len(conv.messages) != 2 || conv.lastUser != "second" || conv.system != "" {
		t.Fatalf("conversation = %+v, %v", conv, err)
	}
}

func TestProviderSelection(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.Config
		want string
	}{
		{"nothing configured", config.Config{}, ""},
		{"only Claude", config.Config{AnthropicAPIKey: "a"}, types.ProviderAnthropic},
		// An Anthropic key next to another provider's does not move the
		// deployment off the provider it runs on.
		{"Gemini and Claude", config.Config{GeminiAPIKey: "g", AnthropicAPIKey: "a"}, types.ProviderGemini},
		{"OpenAI and Claude", config.Config{OpenAIAPIKey: "o", AnthropicAPIKey: "a"}, types.ProviderOpenAI},
		{"Claude named", config.Config{GeminiAPIKey: "g", OpenAIAPIKey: "o", AnthropicAPIKey: "a", AIProvider: "anthropic"}, types.ProviderAnthropic},
		{"OpenAI named over Gemini", config.Config{GeminiAPIKey: "g", OpenAIAPIKey: "o", AIProvider: "openai"}, types.ProviderOpenAI},
		{"a named provider without its key", config.Config{GeminiAPIKey: "g", AIProvider: "anthropic"}, types.ProviderGemini},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NewService(tc.cfg, &fakeQuota{}).GetProvider(context.Background()); got != tc.want {
				t.Fatalf("provider = %q, want %q", got, tc.want)
			}
		})
	}

	// A caller may name Claude; without its key no request leaves the server.
	svc, _, calls := claudeService(t, config.Config{GeminiAPIKey: "g"}, http.StatusOK, claudeAnswer)
	_, err := svc.Chat(tenantCtx(), types.ChatRequest{
		Provider: types.ProviderAnthropic, Messages: []types.ChatMessage{{Role: "user", Content: "hi"}},
	})
	if !isAINotConfigured(err) || len(*calls) != 0 {
		t.Fatalf("err = %v with %d calls, want not configured and none", err, len(*calls))
	}
	// With its key, naming Claude uses it although Gemini is the default.
	svc, _, calls = claudeService(t, config.Config{GeminiAPIKey: "g", AnthropicAPIKey: "a"}, http.StatusOK, claudeAnswer)
	resp, err := svc.Chat(tenantCtx(), types.ChatRequest{
		Provider: types.ProviderAnthropic, Messages: []types.ChatMessage{{Role: "user", Content: "hi"}},
	})
	if err != nil || resp.Provider != types.ProviderAnthropic || len(*calls) != 1 {
		t.Fatalf("named Claude = %+v, %v, %d calls", resp, err, len(*calls))
	}
}
