package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type mockRoundTripper func(req *http.Request) (*http.Response, error)

func (m mockRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return m(req)
}

func TestChatGemini_Formatting(t *testing.T) {
	cfg := config.Config{
		GeminiAPIKey: "gemini-key-123",
		GeminiModel:  "gemini-test-model",
	}

	svc := NewService(cfg, &fakeQuota{})
	impl := svc.(*defaultService)

	var capturedReqBody map[string]any

	impl.client.Transport = mockRoundTripper(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://generativelanguage.googleapis.com/v1beta/models/gemini-test-model:generateContent" {
			t.Errorf("unexpected gemini url: %s", req.URL.String())
		}
		if req.Header.Get("x-goog-api-key") != "gemini-key-123" {
			t.Errorf("unexpected x-goog-api-key header: %s", req.Header.Get("x-goog-api-key"))
		}
		if req.Method != "POST" {
			t.Errorf("unexpected method: %s", req.Method)
		}

		bodyBytes, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(bodyBytes, &capturedReqBody)

		mockResponse := `{
			"candidates": [
				{
					"content": {
						"parts": [
							{"text": "Hello, I am Gemini."}
						]
					}
				}
			]
		}`
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader([]byte(mockResponse))),
		}, nil
	})

	chatReq := types.ChatRequest{
		Messages: []types.ChatMessage{
			{Role: "system", Content: "System prompt"},
			{Role: "user", Content: "User message 1"},
			{Role: "assistant", Content: "Assistant message 1"},
			{Role: "user", Content: "User message 2"},
		},
	}

	resp, err := svc.Chat(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"}), chatReq)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Text != "Hello, I am Gemini." {
		t.Errorf("unexpected response text: %s", resp.Text)
	}
	if resp.Provider != types.ProviderGemini {
		t.Errorf("unexpected provider: %s", resp.Provider)
	}

	// Verify request payload mappings
	sysInstruction, ok := capturedReqBody["system_instruction"].(map[string]any)
	if !ok {
		t.Fatal("expected system_instruction to be present in Gemini request")
	}
	parts, ok := sysInstruction["parts"].([]any)
	if !ok || len(parts) == 0 {
		t.Fatal("expected system_instruction parts to be present")
	}
	partMap, ok := parts[0].(map[string]any)
	if !ok || partMap["text"] != "System prompt" {
		t.Errorf("unexpected system instruction text: %v", partMap["text"])
	}

	contents, ok := capturedReqBody["contents"].([]any)
	if !ok || len(contents) != 3 {
		t.Fatalf("expected 3 chat messages in contents, got %d", len(contents))
	}

	// Msg 1 (User)
	c1 := contents[0].(map[string]any)
	if c1["role"] != "user" {
		t.Errorf("expected role user, got %v", c1["role"])
	}
	p1 := c1["parts"].([]any)[0].(map[string]any)
	if p1["text"] != "User message 1" {
		t.Errorf("expected text, got %v", p1["text"])
	}

	// Msg 2 (Assistant -> mapped to 'model')
	c2 := contents[1].(map[string]any)
	if c2["role"] != "model" {
		t.Errorf("expected role model, got %v", c2["role"])
	}
	p2 := c2["parts"].([]any)[0].(map[string]any)
	if p2["text"] != "Assistant message 1" {
		t.Errorf("expected text, got %v", p2["text"])
	}

	// Msg 3 (User)
	c3 := contents[2].(map[string]any)
	if c3["role"] != "user" {
		t.Errorf("expected role user, got %v", c3["role"])
	}
}

func TestChatOpenAI_Formatting(t *testing.T) {
	cfg := config.Config{
		OpenAIAPIKey: "openai-key-456",
		OpenAIModel:  "gpt-4o-mini",
	}

	svc := NewService(cfg, &fakeQuota{})
	impl := svc.(*defaultService)

	var capturedReqBody map[string]any

	impl.client.Transport = mockRoundTripper(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://api.openai.com/v1/chat/completions" {
			t.Errorf("unexpected openai url: %s", req.URL.String())
		}
		if req.Header.Get("Authorization") != "Bearer openai-key-456" {
			t.Errorf("unexpected authorization header: %s", req.Header.Get("Authorization"))
		}

		bodyBytes, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(bodyBytes, &capturedReqBody)

		mockResponse := `{
			"choices": [
				{
					"message": {
						"role": "assistant",
						"content": "Hello, I am OpenAI."
					}
				}
			],
			"usage": {
				"prompt_tokens": 10,
				"completion_tokens": 5,
				"total_tokens": 15
			}
		}`
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader([]byte(mockResponse))),
		}, nil
	})

	chatReq := types.ChatRequest{
		Provider: types.ProviderOpenAI,
		Messages: []types.ChatMessage{
			{Role: "system", Content: "System prompt"},
			{Role: "user", Content: "User message"},
			{Role: "assistant", Content: "Assistant message"},
		},
	}

	resp, err := svc.Chat(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"}), chatReq)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Text != "Hello, I am OpenAI." {
		t.Errorf("unexpected response text: %s", resp.Text)
	}
	if resp.Provider != types.ProviderOpenAI {
		t.Errorf("unexpected provider: %s", resp.Provider)
	}
	if resp.Usage.TotalTokens != 15 {
		t.Errorf("unexpected usage: %+v", resp.Usage)
	}

	// Verify request payload mappings
	messages, ok := capturedReqBody["messages"].([]any)
	if !ok || len(messages) != 3 {
		t.Fatalf("expected 3 messages, got %v", capturedReqBody["messages"])
	}

	m1 := messages[0].(map[string]any)
	if m1["role"] != "system" || m1["content"] != "System prompt" {
		t.Errorf("unexpected system message: %+v", m1)
	}

	m2 := messages[1].(map[string]any)
	if m2["role"] != "user" || m2["content"] != "User message" {
		t.Errorf("unexpected user message: %+v", m2)
	}

	m3 := messages[2].(map[string]any)
	if m3["role"] != "assistant" || m3["content"] != "Assistant message" {
		t.Errorf("unexpected assistant message: %+v", m3)
	}
}

func TestGenerateText_NoProviderConfigured_BadRequest(t *testing.T) {
	svc := NewService(config.Config{}, &fakeQuota{})
	_, err := svc.GenerateText(context.Background(), types.GenerateRequest{Prompt: "hi"})
	if err == nil {
		t.Fatal("expected error when AI is not configured")
	}
	if !isAINotConfigured(err) {
		t.Fatalf("expected not_configured AI error, got %v", err)
	}
	if status := apperr.HTTPStatus(err); status != http.StatusBadRequest {
		t.Fatalf("status=%d want %d", status, http.StatusBadRequest)
	}
}

// isAINotConfigured reports whether err is the "no LLM key configured" error.
func isAINotConfigured(err error) bool {
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr == nil {
		return false
	}
	details, _ := appErr.Details.(map[string]any)
	if details == nil {
		return false
	}
	reason, _ := details["reason"].(string)
	feature, _ := details["feature"].(string)
	return reason == "not_configured" && feature == "ai"
}
