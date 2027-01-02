package budgeting

import (
	"context"

	budgetingservice "github.com/LinearBits/linear-erp/internal/modules/budgeting/service"
	budgetingtypes "github.com/LinearBits/linear-erp/internal/modules/budgeting/types"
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
	deps pluginkit.ServiceDeps
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := budgetingtypes.PluginSpec()
	svc := budgetingservice.New(deps)
	svc.RegisterApprovalOutcome()
	return &Module{
		Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
			Configurers: map[string]entityplugin.EntityConfigMutator{
				budgetingtypes.EntityBudgetLine: func(cfg *crud.EntityConfig) {
					entityplugin.WithCreateUpdateNormalizers(
						func(ctx context.Context, data map[string]any) error {
							if err := budgetingservice.NormalizeBudgetLineCreate(ctx, data); err != nil {
								return err
							}
							return svc.RejectArchivedParentBudget(ctx, data)
						},
						func(ctx context.Context, data map[string]any) error {
							if err := budgetingservice.NormalizeBudgetLineUpdate(ctx, data); err != nil {
								return err
							}
							return svc.RejectArchivedParentBudget(ctx, data)
						},
					)(cfg)
					cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
						if err := budgetingservice.NormalizeBudgetLineUpdate(ctx, data); err != nil {
							return err
						}
						if data["budget_id"] == nil && deps.CRUD != nil {
							if existing, err := deps.CRUD.Get(ctx, budgetingtypes.EntityBudgetLine, id); err == nil && existing != nil {
								return svc.RejectArchivedParentBudget(ctx, existing)
							}
						}
						return svc.RejectArchivedParentBudget(ctx, data)
					}
				},
			},
			Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
				budgetingservice.RegisterFunctions(registry, svc)
			}),
		}),
		deps: deps,
	}
}

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindingsFrom(registry, "budgeting",
		pluginkit.BindCapability(plugincaps.CapBudgeting, budgetingservice.New(m.deps)),
	)
}

var (
	_ pluginkit.Plugin              = (*Module)(nil)
	_ pluginkit.CapabilityRegistrar = (*Module)(nil)
)
