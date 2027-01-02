package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

type geminiClient struct {
	service *defaultService
}

func (c geminiClient) resolveModel(requested string) string {
	return defaultModel(requested, c.service.cfg.GeminiModel, "gemini-1.5-flash")
}

func (c geminiClient) GenerateText(ctx context.Context, req types.GenerateRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.geminiClient.GenerateText")
	defer span.End()
	model := c.resolveModel(req.Model)
	geminiReq := map[string]any{
		"contents": []any{
			map[string]any{
				"parts": []any{
					map[string]any{"text": req.Prompt},
				},
			},
		},
	}
	geminiReq["generationConfig"] = geminiGenerationConfig(req.MaxTokens, req.Temperature)
	if req.SystemPrompt != "" {
		geminiReq["system_instruction"] = map[string]any{
			"parts": []any{
				map[string]any{"text": req.SystemPrompt},
			},
		}
	}

	var geminiResp geminiGenerateResponse
	if err := c.service.doJSONRequest(ctx, llmJSONRequest{
		providerDisplay:    "Gemini",
		url:                geminiGenerateURL(model),
		statusLabel:        "Gemini",
		marshalEvent:       "ai.gemini.marshal_failed",
		requestBuildEvent:  "ai.gemini.request_build_failed",
		requestFailedEvent: "ai.gemini.request_failed",
		decodeEvent:        "ai.gemini.decode_failed",
		failureLocation:    "ai.service.gemini.GenerateText",
		setHeaders: func(httpReq *http.Request) {
			setGeminiAPIKeyHeader(httpReq, c.service.cfg.GeminiAPIKey)
		},
	}, geminiReq, &geminiResp); err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}

	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return nil, logging.LogInfraErrorAndReturn(ctx, "ai.gemini.empty_response", "ai.service.gemini.GenerateText", "empty", fmt.Errorf("empty response from Gemini"))
	}
	result := &types.GenerateResponse{
		Text:     geminiResp.Candidates[0].Content.Parts[0].Text,
		Model:    model,
		Provider: types.ProviderGemini,
		Usage:    geminiResp.usage(),
	}
	logLLMAudit(ctx, "gemini", req.Prompt, result.Usage.TotalTokens, 0)
	return result, nil
}

func (c geminiClient) Chat(ctx context.Context, req types.ChatRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.geminiClient.Chat")
	defer span.End()
	cleaned, err := normalizeChatMessages(req.Messages)
	if err != nil {
		return nil, err
	}
	model := c.resolveModel(req.Model)
	contents := make([]any, 0, len(cleaned))
	var systemParts []string
	for _, msg := range cleaned {
		if msg.Role == "system" {
			systemParts = append(systemParts, msg.Content)
			continue
		}

		role := "user"
		if msg.Role == "assistant" || msg.Role == "model" {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role": role,
			"parts": []any{
				map[string]any{"text": msg.Content},
			},
		})
	}

	systemPrompt := strings.Join(systemParts, "\n")
	geminiReq := map[string]any{"contents": contents, "generationConfig": geminiGenerationConfig(req.MaxTokens, req.Temperature)}
	if systemPrompt != "" {
		geminiReq["system_instruction"] = map[string]any{
			"parts": []any{
				map[string]any{"text": systemPrompt},
			},
		}
	}

	var geminiResp geminiGenerateResponse
	if err := c.service.doJSONRequest(ctx, llmJSONRequest{
		providerDisplay:    "Gemini",
		url:                geminiGenerateURL(model),
		statusLabel:        "Gemini chat",
		marshalEvent:       "ai.gemini.chat.marshal_failed",
		requestBuildEvent:  "ai.gemini.chat.request_build_failed",
		requestFailedEvent: "ai.gemini.chat.request_failed",
		decodeEvent:        "ai.gemini.chat.decode_failed",
		failureLocation:    "ai.service.gemini.Chat",
		setHeaders: func(httpReq *http.Request) {
			setGeminiAPIKeyHeader(httpReq, c.service.cfg.GeminiAPIKey)
		},
	}, geminiReq, &geminiResp); err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}

	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return nil, logging.LogInfraErrorAndReturn(ctx, "ai.gemini.chat.empty_response", "ai.service.gemini.Chat", "empty", fmt.Errorf("empty response from Gemini chat"))
	}
	result := &types.GenerateResponse{
		Text:     geminiResp.Candidates[0].Content.Parts[0].Text,
		Model:    model,
		Provider: types.ProviderGemini,
		Usage:    geminiResp.usage(),
	}
	logLLMAudit(ctx, "gemini.chat", lastUserMessage(req.Messages), result.Usage.TotalTokens, 0)
	return result, nil
}

type geminiGenerateResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
}

func (r geminiGenerateResponse) usage() types.Usage {
	return types.Usage{
		PromptTokens:     r.UsageMetadata.PromptTokenCount,
		CompletionTokens: r.UsageMetadata.CandidatesTokenCount,
		TotalTokens:      r.UsageMetadata.TotalTokenCount,
	}
}

func geminiGenerationConfig(maxTokens int, temperature float32) map[string]any {
	cfg := map[string]any{"maxOutputTokens": clampMaxTokens(maxTokens)}
	if t, ok := clampTemperature(temperature); ok {
		cfg["temperature"] = t
	}
	return cfg
}

func geminiGenerateURL(model string) string {
	return fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", model)
}

func setGeminiAPIKeyHeader(req *http.Request, apiKey string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)
}
