package bookings

import (
	"context"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/bookings/online"
	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	bookingstypes "github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct {
	pluginkit.Plugin
	svc *bookingsservice.Service
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := bookingstypes.PluginSpec()
	svc := bookingsservice.New(deps)
	page := online.New(deps, svc)
	mails := bookingsservice.CustomerMail(deps, page.ManageURL)
	mails.Register()
	return &Module{svc: svc, Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			bookingstypes.EntityBookingService: entityplugin.WithCreateUpdateNormalizers(
				bookingsservice.NormalizeBookingServiceCreate,
				bookingsservice.NormalizeBookingServiceUpdate,
			),
			bookingstypes.EntityAppointment: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = bookingsservice.NormalizeAppointmentCreate
				cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
					stored, _, err := deps.CRUD.ListForUpdate(ctx, bookingstypes.EntityAppointment, map[string]any{"id": id}, 1, 0)
					if err != nil {
						return err
					}
					if err := bookingsservice.NormalizeAppointmentUpdate(ctx, data); err != nil || len(stored) == 0 {
						return err
					}
					return svc.PrepareMove(ctx, stored[0], data)
				}
				cfg.BeforeCreate = svc.ValidateAppointmentCreate
				cfg.AfterCreate = mails.Created
				cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
					if err := svc.ValidateAppointmentUpdate(ctx, id, data); err != nil {
						return err
					}
					return mails.Updating(ctx, id, data)
				}
				cfg.AfterLifecycle = svc.AfterAppointmentLifecycle
				// staff_id is an employee of this company, not any id.
				entityplugin.WithPartyRefs(deps.CRUD, bookingstypes.EntityAppointment,
					entityplugin.PartyRef{Field: "staff_id", Kind: entityplugin.PartyEmployee, Label: "staff member"},
				)(cfg)
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			bookingsservice.RegisterFunctions(registry, svc)
			online.RegisterFunctions(registry, page)
		}),
		PublicRoutes: pluginkit.WithChiRouter(func(r chi.Router) { page.Mount(r) }),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)

// RegisterCapabilities publishes bookings' side of billing bookings on till
// sales and sales invoices.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapBookingBilling, plugincaps.SourceBillingPort(m.svc)),
	)
}
