package http

import (
	"net/http"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (h *IntegrationsHandler) handleInvokeLLM(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "integration", "invoke_llm")
	var payload map[string]any
	if err := platformhttp.DecodeJSONObject(r, &payload); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	prompt, _ := payload["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("prompt is required"))
		return
	}
	systemPrompt, _ := payload["system_prompt"].(string)
	model, _ := payload["model"].(string)

	text, respModel, provider, err := h.ai.GenerateSimple(r.Context(), prompt, systemPrompt, model)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"response": text,
		"model":    respModel,
		"provider": provider,
	})
}

func (h *IntegrationsHandler) handleGenerateImage(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "integration", "generate_image")
	var payload map[string]any
	if err := platformhttp.DecodeJSONObject(r, &payload); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	prompt, _ := payload["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("prompt is required"))
		return
	}
	// The AI module meters the image against the tenant's monthly AI budget.
	imageURL, err := h.ai.GenerateImage(r.Context(), prompt)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"image_url": imageURL})
}
