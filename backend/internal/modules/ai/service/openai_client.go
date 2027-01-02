package service

import (
	"context"
	"fmt"
	"net/http"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

type openAIClient struct {
	service *defaultService
}

func (c openAIClient) resolveModel(requested string) string {
	return defaultModel(requested, c.service.cfg.OpenAIModel, "gpt-4o-mini")
}

func (c openAIClient) GenerateText(ctx context.Context, req types.GenerateRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.openAIClient.GenerateText")
	defer span.End()
	model := c.resolveModel(req.Model)
	messages := []map[string]string{}
	if req.SystemPrompt != "" {
		messages = append(messages, map[string]string{"role": "system", "content": req.SystemPrompt})
	}
	messages = append(messages, map[string]string{"role": "user", "content": req.Prompt})

	var openaiResp openAIChatResponse
	if err := c.service.doJSONRequest(ctx, llmJSONRequest{
		providerDisplay:    "OpenAI",
		url:                "https://api.openai.com/v1/chat/completions",
		statusLabel:        "OpenAI",
		marshalEvent:       "ai.openai.marshal_failed",
		requestBuildEvent:  "ai.openai.request_build_failed",
		requestFailedEvent: "ai.openai.request_failed",
		decodeEvent:        "ai.openai.decode_failed",
		failureLocation:    "ai.service.openai.GenerateText",
		setHeaders: func(httpReq *http.Request) {
			setOpenAIHeaders(httpReq, c.service.cfg.OpenAIAPIKey)
		},
	}, openAIChatPayload(model, messages, req.MaxTokens, req.Temperature), &openaiResp); err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}

	if len(openaiResp.Choices) == 0 {
		return nil, logging.LogInfraErrorAndReturn(ctx, "ai.openai.empty_response", "ai.service.openai.GenerateText", "empty", fmt.Errorf("empty response from OpenAI"))
	}
	result := openAIChatResult(openaiResp, model)
	logLLMAudit(ctx, "openai", req.Prompt, result.Usage.TotalTokens, 0)
	return result, nil
}

func (c openAIClient) Chat(ctx context.Context, req types.ChatRequest) (*types.GenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.openAIClient.Chat")
	defer span.End()
	cleaned, err := normalizeChatMessages(req.Messages)
	if err != nil {
		return nil, err
	}
	model := c.resolveModel(req.Model)
	messages := make([]map[string]string, 0, len(cleaned))
	for _, msg := range cleaned {
		role := msg.Role
		if role == "model" {
			role = "assistant"
		}
		messages = append(messages, map[string]string{
			"role":    role,
			"content": msg.Content,
		})
	}

	var openaiResp openAIChatResponse
	if err := c.service.doJSONRequest(ctx, llmJSONRequest{
		providerDisplay:    "OpenAI",
		url:                "https://api.openai.com/v1/chat/completions",
		statusLabel:        "OpenAI chat",
		marshalEvent:       "ai.openai.chat.marshal_failed",
		requestBuildEvent:  "ai.openai.chat.request_build_failed",
		requestFailedEvent: "ai.openai.chat.request_failed",
		decodeEvent:        "ai.openai.chat.decode_failed",
		failureLocation:    "ai.service.openai.Chat",
		setHeaders: func(httpReq *http.Request) {
			setOpenAIHeaders(httpReq, c.service.cfg.OpenAIAPIKey)
		},
	}, openAIChatPayload(model, messages, req.MaxTokens, req.Temperature), &openaiResp); err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}

	if len(openaiResp.Choices) == 0 {
		return nil, logging.LogInfraErrorAndReturn(ctx, "ai.openai.chat.empty_response", "ai.service.openai.Chat", "empty", fmt.Errorf("empty response from OpenAI chat"))
	}
	result := openAIChatResult(openaiResp, model)
	logLLMAudit(ctx, "openai.chat", lastUserMessage(req.Messages), result.Usage.TotalTokens, 0)
	return result, nil
}

func openAIChatPayload(model string, messages []map[string]string, maxTokens int, temperature float32) map[string]any {
	payload := map[string]any{
		"model":                 model,
		"messages":              messages,
		"max_completion_tokens": clampMaxTokens(maxTokens),
	}
	if t, ok := clampTemperature(temperature); ok {
		payload["temperature"] = t
	}
	return payload
}

type openAIChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

func openAIChatResult(resp openAIChatResponse, model string) *types.GenerateResponse {
	return &types.GenerateResponse{
		Text:     resp.Choices[0].Message.Content,
		Model:    model,
		Provider: types.ProviderOpenAI,
		Usage: types.Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	}
}

func setOpenAIHeaders(req *http.Request, apiKey string) {
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
}
