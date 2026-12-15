package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// brandRecord is a manufacturer label. It is active through is_active.
type brandRecord struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

func normalizeBrandCreate(_ context.Context, data map[string]any) error {
	return prepareBrandWrite(data, false)
}

func normalizeBrandUpdate(_ context.Context, _ string, data map[string]any) error {
	return prepareBrandWrite(data, true)
}

func prepareBrandWrite(data map[string]any, update bool) error {
	if data == nil {
		return apperr.Validation("brand data is required")
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a brand has no status; use is_active")
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "name is required"},
	}, update); err != nil {
		return err
	}
	return normalizeBrandActive(data, !update)
}

func normalizeBrandActive(data map[string]any, create bool) error {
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
