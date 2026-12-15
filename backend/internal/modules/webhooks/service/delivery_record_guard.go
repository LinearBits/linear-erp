package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func newDeliveryRecordService(entity, message string, deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor(entity, "webhooks")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	forbid := func() error { return apperr.Forbidden(message) }
	cfg.NormalizeCreate = func(context.Context, map[string]any) error { return forbid() }
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error { return forbid() }
	cfg.BeforeDelete = func(context.Context, string) error { return forbid() }
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}
