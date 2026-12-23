package support

import (
	"context"
	"errors"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	supportservice "github.com/LinearBits/linear-erp/internal/modules/support/service"
	supporttypes "github.com/LinearBits/linear-erp/internal/modules/support/types"
	"github.com/LinearBits/linear-erp/internal/platform/assignmentnotice"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct{ pluginkit.Plugin }

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := supporttypes.PluginSpec()
	svc := supportservice.New(deps)
	assigned := assignmentnotice.Notifier{
		Deps: deps, Entity: supporttypes.EntitySupportCase, Noun: "Case", NumberField: "case_number", Link: "/support/cases?record=",
	}
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			supporttypes.EntitySupportCase: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(
					svc.NormalizeNewSupportCase,
					supportservice.NormalizeSupportCaseUpdate,
				)(cfg)
				cfg.BeforeCreate = svc.OpenedAtBeforeCreate
				cfg.AfterCreate = assigned.Created
				cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
					return errors.Join(svc.OpenedAtBeforeUpdate(ctx, id, data), assigned.Updating(ctx, id, data))
				}
				cfg.EventCreated = events.SupportCaseCreated
				cfg.StatusEvents = map[string]events.Type{
					"resolved": events.SupportCaseResolved,
					"closed":   events.SupportCaseClosed,
				}
				// assigned_to_id is a user of this company, not any id.
				entityplugin.WithPartyRefs(deps.CRUD, supporttypes.EntitySupportCase,
					entityplugin.PartyRef{Field: "assigned_to_id", Kind: entityplugin.PartyUser, Label: "assignee"},
				)(cfg)
			},
			supporttypes.EntitySupportArticle: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = supportservice.NormalizeSupportArticleCreate
				cfg.NormalizeUpdate = svc.NormalizeSupportArticleUpdate
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			supportservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
