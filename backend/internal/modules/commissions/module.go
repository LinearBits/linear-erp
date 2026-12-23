package commissions

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionsservice "github.com/LinearBits/linear-erp/internal/modules/commissions/service"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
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
	payroll plugincaps.CommissionPayrollPort
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	svc := commissionsservice.New(deps)
	spec := commissionstypes.PluginSpec()
	return &Module{payroll: svc, Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			commissionstypes.EntityCommissionRule: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(
					commissionsservice.NormalizeCommissionRuleCreate,
					commissionsservice.NormalizeCommissionRulePatch,
				)(cfg)
				cfg.BeforeUpdate = crud.UpdateHookFromHook(commissionsservice.NormalizeCommissionRuleUpdate)
			},
			commissionstypes.EntityCommissionEntry: func(cfg *crud.EntityConfig) {
				// Generic creates/updates (API, UI, workflows) only; the sale,
				// void and return subscribers write through the CRUD port.
				cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
					if err := commissionsservice.NormalizeCommissionEntryCreate(ctx, data); err != nil {
						return err
					}
					return svc.PrepareManualEntryCreate(ctx, data)
				}
				cfg.BeforeUpdate = svc.GuardEntryUpdate
				cfg.BeforeDelete = svc.GuardEntryDelete
				// Voiding goes through voidCommissionEntries, which reverses
				// an approved entry's accrual.
				cfg.Voidable, cfg.NoVoidable = false, true
				// Money owed or paid is voided, never archived: an archived
				// pending entry would hide an unpaid commission.
				cfg.Archivable, cfg.NoArchivable = false, true
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			commissionsservice.RegisterFunctions(registry, svc)
		}),
		Subscribers: func(bus *events.Bus) {
			svc.RegisterSubscribers(bus)
		},
	})}
}

// RegisterCapabilities publishes commissions.payroll.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapCommissionPayroll, m.payroll),
	)
}

var _ pluginkit.Plugin = (*Module)(nil)
