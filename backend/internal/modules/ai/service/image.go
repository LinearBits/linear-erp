package service

import (
	"context"
	"net/http"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

type openAIImageResponse struct {
	Data []struct {
		URL string `json:"url"`
	} `json:"data"`
}

// GenerateImage creates one 1024x1024 image with OpenAI and returns its URL.
// It is metered like a text request: one image uses one request of the
// tenant's monthly AI budget when it runs on the platform key.
func (s *defaultService) GenerateImage(ctx context.Context, prompt string) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.defaultService.GenerateImage")
	defer span.End()
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", apperr.BadRequest("prompt is required")
	}
	apiKey := s.cfg.OpenAIAPIKey
	if apiKey == "" {
		return "", apperr.ServiceUnavailable("image generation provider is not configured; set OPENAI_API_KEY").WithDetails(map[string]any{
			"reason":   "not_configured",
			"feature":  "ai_image",
			"required": []string{"OPENAI_API_KEY"},
		})
	}
	var imageURL string
	err := s.metered(ctx, func() (int, error) {
		var resp openAIImageResponse
		if err := s.doJSONRequest(ctx, llmJSONRequest{
			providerDisplay:    "OpenAI",
			url:                "https://api.openai.com/v1/images/generations",
			statusLabel:        "OpenAI image",
			marshalEvent:       "ai.openai.image.marshal_failed",
			requestBuildEvent:  "ai.openai.image.request_build_failed",
			requestFailedEvent: "ai.openai.image.request_failed",
			decodeEvent:        "ai.openai.image.decode_failed",
			failureLocation:    "ai.service.openai.GenerateImage",
			setHeaders: func(httpReq *http.Request) {
				setOpenAIHeaders(httpReq, apiKey)
			},
		}, map[string]any{"model": "dall-e-3", "prompt": prompt, "n": 1, "size": "1024x1024"}, &resp); err != nil {
			return 0, err
		}
		if len(resp.Data) > 0 {
			imageURL = resp.Data[0].URL
		}
		return 0, nil
	})
	if err != nil {
		observability.RecordSpanError(span, err)
		return "", err
	}
	return imageURL, nil
}
