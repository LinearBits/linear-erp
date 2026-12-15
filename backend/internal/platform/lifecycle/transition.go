// Package lifecycle provides declarative status-transition helpers for
// map-based entity payloads used by promoted/entity modules.
package lifecycle

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Transition is a declarative status change applied to a map[string]any entity.
type Transition struct {
	EntityLabel     string   // e.g. "campaign" — used in default error messages
	From            []string // allowed source statuses (empty = any except To)
	To              string   // destination status
	TimestampField  string   // optional RFC3339 field stamped on success
	DefaultFrom     string   // if status missing/empty, treat as this
	AllowIdempotent bool     // if true and status==To, return nil; else "already {To}"

	// Optional message overrides (preserve module-specific wording).
	RequiredMessage string
	AlreadyMessage  string
	FromMessage     string
}

// NormalizeFunc is typically a module's Normalize*Update hook.
type NormalizeFunc func(ctx context.Context, data map[string]any) error

// StatusOf returns the lowercased trimmed status, or defaultStatus when empty.
func StatusOf(data map[string]any, defaultStatus string) string {
	if data == nil {
		return strings.ToLower(strings.TrimSpace(defaultStatus))
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"])))
	if status == "" {
		return strings.ToLower(strings.TrimSpace(defaultStatus))
	}
	return status
}

// ApplyTransition mutates data in place, then calls normalize when non-nil.
func ApplyTransition(ctx context.Context, data map[string]any, cfg Transition, normalize NormalizeFunc) error {
	if err := guardTransition(data, cfg); err != nil {
		return err
	}
	// Idempotent success: already at destination — do not re-stamp or re-normalize.
	if cfg.AllowIdempotent && data != nil {
		status := StatusOf(data, cfg.DefaultFrom)
		if status == strings.ToLower(strings.TrimSpace(cfg.To)) {
			return nil
		}
	}
	data["status"] = cfg.To
	if field := strings.TrimSpace(cfg.TimestampField); field != "" {
		data[field] = time.Now().UTC().Format(time.RFC3339)
	}
	if normalize != nil {
		return normalize(ctx, data)
	}
	return nil
}

func guardTransition(data map[string]any, cfg Transition) error {
	label := strings.TrimSpace(cfg.EntityLabel)
	if label == "" {
		label = "entity"
	}
	if data == nil {
		msg := strings.TrimSpace(cfg.RequiredMessage)
		if msg == "" {
			msg = label + " is required"
		}
		return apperr.Validation(msg)
	}

	status := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"])))
	if status == "" {
		status = strings.ToLower(strings.TrimSpace(cfg.DefaultFrom))
	}

	to := strings.ToLower(strings.TrimSpace(cfg.To))
	if status == to {
		if cfg.AllowIdempotent {
			return nil
		}
		msg := strings.TrimSpace(cfg.AlreadyMessage)
		if msg == "" {
			msg = fmt.Sprintf("%s is already %s", label, to)
		}
		return apperr.Validation(msg)
	}

	if len(cfg.From) > 0 {
		ok := false
		for _, from := range cfg.From {
			if status == strings.ToLower(strings.TrimSpace(from)) {
				ok = true
				break
			}
		}
		if !ok {
			msg := strings.TrimSpace(cfg.FromMessage)
			if msg == "" {
				parts := make([]string, 0, len(cfg.From))
				for _, from := range cfg.From {
					f := strings.ToLower(strings.TrimSpace(from))
					if f != "" {
						parts = append(parts, f)
					}
				}
				msg = fmt.Sprintf("only %s %ss can transition to %s", strings.Join(parts, " or "), label, to)
			}
			return apperr.Validation(msg)
		}
	}
	return nil
}
