package auth

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// userPreference is one settings row per user. The account save merges it
// (preferences.Service); the generic entity API only reads it.
type userPreference struct {
	ID     string `json:"id"`
	UserID string `json:"user_id"`
}

func newUserPreferenceService(deps pluginkit.ServiceDeps) *crud.BaseService[userPreference] {
	cfg := crud.EntityConfigFor("UserPreference", "auth")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = func(context.Context, map[string]any) error {
		return userPreferenceWriteForbidden()
	}
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error {
		return userPreferenceWriteForbidden()
	}
	cfg.BeforeDelete = func(context.Context, string) error {
		return userPreferenceWriteForbidden()
	}
	return crud.NewBaseServiceFromDeps[userPreference](cfg, deps)
}

func userPreferenceWriteForbidden() error {
	return apperr.Forbidden("a user preference is saved with the account and cannot be edited here")
}
