package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func newIdempotencyRecordService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("IdempotencyRecord", "system")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	forbid := func() error {
		return apperr.Forbidden("a sale or return writes an idempotency record; a generic save cannot replay one")
	}
	cfg.NormalizeCreate = func(context.Context, map[string]any) error { return forbid() }
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error { return forbid() }
	cfg.BeforeDelete = func(context.Context, string) error { return forbid() }
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}
