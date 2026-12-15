package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestClassifyLLMStatus(t *testing.T) {
	if err := classifyLLMStatus("Gemini", http.StatusOK); err != nil {
		t.Fatalf("200 should be nil, got %v", err)
	}
	if err := classifyLLMStatus("OpenAI", http.StatusBadRequest); apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("400 -> BadRequest, got %v", err)
	}
	// A rejected platform key must not reach the client as its own 401.
	if err := classifyLLMStatus("OpenAI", http.StatusUnauthorized); apperr.ToCode(err) != apperr.CodeServiceUnavailable {
		t.Fatalf("401 -> ServiceUnavailable, got %v", err)
	}
	if err := classifyLLMStatus("OpenAI", http.StatusTooManyRequests); apperr.ToCode(err) != apperr.CodeRateLimited {
		t.Fatalf("429 -> RateLimited, got %v", err)
	}
}

func TestDoJSONRequest_UsesFallbackDeadlineAndCapsResponseSize(t *testing.T) {
	svc := NewService(config.Config{GeminiAPIKey: "k"}, &fakeQuota{}).(*defaultService)

	var seenDeadline bool
	oversized := bytes.Repeat([]byte("a"), maxAIResponseBytes+32)
	payload := append([]byte(`{"text":"`), oversized...)
	payload = append(payload, []byte(`"}`)...)

	svc.client.Transport = mockRoundTripper(func(req *http.Request) (*http.Response, error) {
		_, ok := req.Context().Deadline()
		seenDeadline = ok && req.Context().Err() == nil
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader(payload)),
		}, nil
	})

	var out map[string]any
	err := svc.doJSONRequest(context.Background(), llmJSONRequest{
		providerDisplay:    "Gemini",
		url:                "https://example.test",
		statusLabel:        "Gemini",
		marshalEvent:       "m",
		requestBuildEvent:  "b",
		requestFailedEvent: "f",
		decodeEvent:        "d",
		failureLocation:    "loc",
	}, map[string]string{"q": "hi"}, &out)

	if !seenDeadline {
		t.Fatal("expected request context to carry a non-expired fallback deadline when AITimeoutSeconds=0")
	}
	if err == nil || (!strings.Contains(err.Error(), "exceeded") && !strings.Contains(strings.ToLower(err.Error()), "unexpected eof")) {
		t.Fatalf("expected oversized response decode failure, got %v", err)
	}
}
