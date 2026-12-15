package auth

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func newRoleTemplateService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("RoleTemplate", "auth")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectRoleTemplateWrite
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error {
		return roleTemplateWriteForbidden()
	}
	cfg.BeforeDelete = func(context.Context, string) error {
		return roleTemplateWriteForbidden()
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func rejectRoleTemplateWrite(context.Context, map[string]any) error {
	return roleTemplateWriteForbidden()
}

func roleTemplateWriteForbidden() error {
	return apperr.Forbidden("a role template cannot grant permissions; createCustomRole and updateCustomRolePermissions own grants")
}
