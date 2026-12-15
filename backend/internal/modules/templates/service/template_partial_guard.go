package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// NewTemplatePartialService constructs the read-only guard service for TemplatePartial.
func NewTemplatePartialService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("TemplatePartial", "templates")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	forbid := func() error {
		return apperr.Forbidden("a template save writes a partial; a generic save cannot replace it")
	}
	cfg.NormalizeCreate = func(context.Context, map[string]any) error { return forbid() }
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error { return forbid() }
	cfg.BeforeDelete = func(context.Context, string) error { return forbid() }
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}
