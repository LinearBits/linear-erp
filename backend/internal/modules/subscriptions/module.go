package subscriptions

import (
	"context"
	"time"

	subscriptionsservice "github.com/LinearBits/linear-erp/internal/modules/subscriptions/service"
	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct{ pluginkit.Plugin }

// RegisterJobs hands the server the nightly renewals: the embedded interface
// does not show that the plugin has any.
func (m *Module) RegisterJobs(deps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	if jobs, ok := m.Plugin.(pluginkit.JobRegistrar); ok {
		jobs.RegisterJobs(deps, register)
	}
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := subscriptionstypes.PluginSpec()
	svc := subscriptionsservice.New(deps)
	actions := functions.NewRegistry()
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			subscriptionstypes.EntityCustomerSubscription: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeCreate
				cfg.NormalizeUpdate = svc.NormalizeUpdate
			},
			subscriptionstypes.EntitySubscriptionPlan: entityplugin.WithCreateUpdateNormalizers(
				func(ctx context.Context, data map[string]any) error {
					if err := subscriptionsservice.NormalizeSubscriptionPlanCreate(ctx, data); err != nil {
						return err
					}
					return svc.RequireDeferredRevenueAccount(ctx, data)
				},
				func(ctx context.Context, data map[string]any) error {
					if err := subscriptionsservice.NormalizeSubscriptionPlanUpdate(ctx, data); err != nil {
						return err
					}
					return svc.RequireDeferredRevenueAccount(ctx, data)
				},
			),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			actions = registry
			subscriptionsservice.RegisterFunctions(registry, svc)
		}),
		Jobs: func(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
			pool := jdeps.EffectivePool(deps.DB)
			renewals := subscriptionsservice.NewRenewalJob(pool, deps.TxMgr, func() subscriptionsservice.InvoiceCreator {
				if svc := crud.DefaultRegistry().Get("Invoice"); svc != nil {
					return svc
				}
				return nil
			}, deps.IsPluginEnabled).WithActions(actions.Ask)
			if deps.Registry != nil {
				renewals.WithInvoiceReads(pluginkit.NewPort(deps.Registry, pluginkit.FinanceDocumentsCapability).Resolve)
				renewals.WithInvoiceEmails(func(ctx context.Context) (plugincaps.InvoiceEmailPort, bool, error) {
					return pluginkit.ResolveOptional(ctx, deps.Registry, pluginkit.InvoiceEmailCapability)
				})
				renewals.WithDunningMail(deps)
			}
			register(pluginkit.BackgroundJobSpec{
				Name: "subscription-renewals",
				Run: func(ctx context.Context) {
					// 00:30 UTC daily on one replica; bills periods due by each company's local today.
					jobs.RunDailyAt(ctx, pool, "subscription-renewals", jobs.AdvisoryLockKeySubscriptionRenewals, 30*time.Minute, renewals.RunDaily)
				},
			})
		},
	})}
}

var (
	_ pluginkit.Plugin       = (*Module)(nil)
	_ pluginkit.JobRegistrar = (*Module)(nil)
)
