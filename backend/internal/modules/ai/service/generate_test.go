package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func generateService(t *testing.T, cfg config.Config, reply string) (*defaultService, *[]map[string]any) {
	t.Helper()
	impl := NewService(cfg, &fakeQuota{}).(*defaultService)
	var requests []map[string]any
	impl.client.Transport = mockRoundTripper(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		body["__url"] = req.URL.String()
		requests = append(requests, body)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader([]byte(reply)))}, nil
	})
	return impl, &requests
}

func TestGenerateRefusesAModelThePlatformDoesNotEnable(t *testing.T) {
	t.Setenv("AI_ALLOWED_MODELS", "gemini-2.5-pro")
	svc, requests := generateService(t, config.Config{GeminiAPIKey: "k", GeminiModel: "gemini-2.5-flash"}, `{}`)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})

	_, err := svc.Generate(ctx, plugincaps.AITextRequest{
		Messages:     []plugincaps.AIMessage{{Role: "user", Content: "hi"}},
		Model:        "claude-opus-4-1",
		RequireModel: true,
	})
	if err == nil || !strings.Contains(err.Error(), `AI model "claude-opus-4-1" is not enabled`) ||
		!strings.Contains(err.Error(), "gemini-2.5-flash") {
		t.Fatalf("err = %v, want a refusal naming the model and the platform default", err)
	}
	if len(*requests) != 0 {
		t.Fatal("a refused model must not reach the provider")
	}
}

func TestGenerateRunsTheRequestedModelAndReportsUsage(t *testing.T) {
	t.Setenv("AI_ALLOWED_MODELS", "gemini-2.5-pro")
	reply := `{"candidates":[{"content":{"parts":[{"text":"answer"}]}}],"usageMetadata":{"promptTokenCount":11,"candidatesTokenCount":7,"totalTokenCount":18}}`
	svc, requests := generateService(t, config.Config{GeminiAPIKey: "k", GeminiModel: "gemini-2.5-flash"}, reply)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})

	resp, err := svc.Generate(ctx, plugincaps.AITextRequest{
		Messages: []plugincaps.AIMessage{
			{Role: "system", Content: "be brief"}, {Role: "user", Content: "q1"},
			{Role: "assistant", Content: "a1"}, {Role: "user", Content: "q2"},
		},
		Model: "gemini-2.5-pro", RequireModel: true, MaxTokens: 300, Temperature: 0.2,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.Text != "answer" || resp.Model != "gemini-2.5-pro" || resp.Provider != "gemini" ||
		resp.PromptTokens != 11 || resp.CompletionTokens != 7 || resp.TotalTokens != 18 {
		t.Fatalf("response = %+v", resp)
	}
	if len(*requests) != 1 {
		t.Fatalf("provider calls = %d, want 1", len(*requests))
	}
	sent := (*requests)[0]
	if !strings.Contains(sent["__url"].(string), "/models/gemini-2.5-pro:generateContent") {
		t.Fatalf("url = %v", sent["__url"])
	}
	generation, _ := sent["generationConfig"].(map[string]any)
	if generation["maxOutputTokens"] != float64(300) || generation["temperature"] == nil {
		t.Fatalf("generationConfig = %v, want the requested limit and temperature", generation)
	}
	if contents, _ := sent["contents"].([]any); len(contents) != 3 {
		t.Fatalf("contents = %v, want the three non-system turns with their roles", sent["contents"])
	}
}

func TestGenerateWithoutAModelUsesThePlatformDefault(t *testing.T) {
	reply := `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`
	svc, requests := generateService(t, config.Config{OpenAIAPIKey: "k", OpenAIModel: "gpt-4.1-mini"}, reply)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})

	resp, err := svc.Generate(ctx, plugincaps.AITextRequest{
		Messages: []plugincaps.AIMessage{{Role: "user", Content: "hi"}}, RequireModel: true,
	})
	if err != nil || resp.Model != "gpt-4.1-mini" || resp.Provider != "openai" {
		t.Fatalf("resp=%+v err=%v, want the configured default model", resp, err)
	}
	if (*requests)[0]["model"] != "gpt-4.1-mini" {
		t.Fatalf("request model = %v", (*requests)[0]["model"])
	}
}
