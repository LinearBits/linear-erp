package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func NewTaskTemplateService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("TaskTemplate", "collaboration")
	cfg.NormalizeCreate = func(_ context.Context, data map[string]any) error {
		return normalizeTaskTemplate(data, true)
	}
	cfg.NormalizeUpdate = func(_ context.Context, _ string, data map[string]any) error {
		return normalizeTaskTemplate(data, false)
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func normalizeTaskTemplate(data map[string]any, create bool) error {
	if _, ok := data["status"]; ok {
		return apperr.Validation("a task template is active through is_active and does not store status")
	}
	if err := normalizeTaskTemplateActive(data, create); err != nil {
		return err
	}
	return normalizeTaskTemplateDefaultStatus(data, create)
}

func normalizeTaskTemplateActive(data map[string]any, create bool) error {
	raw, ok := data["is_active"]
	if !ok {
		if create {
			data["is_active"] = true
		}
		return nil
	}
	active, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_active must be true or false")
	}
	data["is_active"] = active
	return nil
}

func normalizeTaskTemplateDefaultStatus(data map[string]any, create bool) error {
	raw, ok := data["default_status"]
	if !ok || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create {
			data["default_status"] = "todo"
		}
		return nil
	}
	status := strings.TrimSpace(conv.AsString(raw))
	if _, known := taskStatuses[strings.ToLower(status)]; !known {
		return apperr.Validation("a task template default status must be a task or help-desk status")
	}
	data["default_status"] = status
	return nil
}
