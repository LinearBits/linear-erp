package service

import (
	"context"
	"fmt"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A webhook is active (delivered to) or disabled.
const (
	webhookStatusActive   = "active"
	webhookStatusDisabled = "disabled"
)

// Signing secrets are 16 to 150 bytes (the encrypted form fits the queue column).
const (
	minRawWebhookSecretBytes = 16
	maxRawWebhookSecretBytes = 150
)

type webhookDomainWriteKey struct{}

func withWebhookDomainWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, webhookDomainWriteKey{}, true)
}

func requireWebhookDomainWrite(ctx context.Context) error {
	if v, _ := ctx.Value(webhookDomainWriteKey{}).(bool); v {
		return nil
	}
	return apperr.Forbidden("a webhook is saved through registerWebhook, updateWebhook, or deleteWebhook")
}

func (s *DefaultWebhookService) prepareWebhookWrite(data map[string]any, creating bool) error {
	if data == nil {
		return apperr.Validation("webhook data is required")
	}

	if rawName, hasName := data["name"]; hasName {
		nameStr, ok := rawName.(string)
		if !ok {
			return apperr.Validation("webhook name must be text")
		}
		trimmed := strings.TrimSpace(nameStr)
		if len([]rune(trimmed)) > 120 {
			return apperr.Validation("webhook name must be at most 120 characters")
		}
		data["name"] = trimmed
	}

	rawURL, hasURL := data["url"]
	if creating || hasURL {
		urlString, ok := rawURL.(string)
		if !ok || strings.TrimSpace(urlString) == "" {
			return apperr.Validation("webhook url is required")
		}
		if _, err := ValidateWebhookURL(urlString); err != nil {
			return apperr.Validation("This endpoint cannot be used: " + err.Error())
		}
		data["url"] = strings.TrimSpace(urlString)
	}

	if status, ok := data["status"]; ok {
		if status != webhookStatusActive && status != webhookStatusDisabled {
			return apperr.Validation("webhook status must be active or disabled")
		}
	}

	rawEvents, hasEvents := data["events"]
	if creating || hasEvents {
		events, err := normalizeWebhookEvents(rawEvents)
		if err != nil {
			return apperr.Validation(err.Error())
		}
		if len(events) == 0 {
			return apperr.Validation("at least one event type is required")
		}
		data["events"] = events
	}

	// Every delivery is signed, so a webhook always has a secret.
	rawSecret, hasSecret := data["secret"]
	if !hasSecret && !creating {
		return nil
	}
	secret, ok := rawSecret.(string)
	if !ok {
		return apperr.Validation("webhook signing secret is required")
	}
	if strings.HasPrefix(secret, secretCipherPrefix) {
		if _, err := s.resolveHookSecret(secret); err != nil {
			return apperr.Validation("webhook secret ciphertext is invalid")
		}
		return nil
	}
	if len(secret) < minRawWebhookSecretBytes {
		return apperr.Validation(fmt.Sprintf("webhook signing secret must be at least %d characters", minRawWebhookSecretBytes))
	}
	if len(secret) > maxRawWebhookSecretBytes {
		return apperr.Validation(fmt.Sprintf(
			"webhook secret must not exceed %d bytes (got %d)",
			maxRawWebhookSecretBytes,
			len(secret),
		))
	}
	stored, err := s.encryptWebhookSecretForStorage(secret)
	if err != nil {
		return fmt.Errorf("encrypt webhook secret for storage: %w", err)
	}
	data["secret"] = stored
	return nil
}

func normalizeWebhookEvents(raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	switch value := raw.(type) {
	case []string:
		return cleanWebhookEvents(value)
	case []any:
		events := make([]string, 0, len(value))
		for _, item := range value {
			event, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("webhook events must be an array of strings")
			}
			events = append(events, event)
		}
		return cleanWebhookEvents(events)
	default:
		return nil, fmt.Errorf("webhook events must be an array of strings")
	}
}

func cleanWebhookEvents(events []string) ([]string, error) {
	out := make([]string, 0, len(events))
	seen := make(map[string]struct{}, len(events))
	for _, event := range events {
		event = strings.TrimSpace(event)
		if event == "" {
			return nil, fmt.Errorf("webhook event types must not be empty")
		}
		if _, exists := seen[event]; exists {
			continue
		}
		seen[event] = struct{}{}
		out = append(out, event)
	}
	return out, nil
}
