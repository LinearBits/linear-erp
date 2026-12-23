package reservations

import (
	"context"

	reservationsservice "github.com/LinearBits/linear-erp/internal/modules/reservations/service"
	reservationstypes "github.com/LinearBits/linear-erp/internal/modules/reservations/types"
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
	spec := reservationstypes.PluginSpec()
	svc := reservationsservice.New(deps)
	mails := reservationsservice.CustomerMail(deps)
	mails.Register()
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			reservationstypes.EntityReservation: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = reservationsservice.NormalizeReservationCreate
				cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
					rows, _, err := deps.CRUD.ListForUpdate(ctx, reservationstypes.EntityReservation, map[string]any{"id": id}, 1, 0)
					if err != nil {
						return err
					}
					if err := reservationsservice.NormalizeReservationUpdate(ctx, data); err != nil || len(rows) == 0 {
						return err
					}
					return svc.PrepareReservationUpdate(ctx, rows[0], data)
				}
				// Double booking / seat capacity is checked on every write.
				cfg.BeforeCreate = svc.BeforeCreateReservation
				cfg.AfterCreate = mails.Created
				cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
					if err := svc.BeforeUpdateReservation(ctx, id, data); err != nil {
						return err
					}
					return mails.Updating(ctx, id, data)
				}
				cfg.AfterLifecycle = svc.AfterReservationLifecycle
			},
			reservationstypes.EntityTableLayout: entityplugin.WithCreateUpdateNormalizers(
				reservationsservice.NormalizeTableLayoutCreate,
				reservationsservice.NormalizeTableLayoutUpdate,
			),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			reservationsservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
