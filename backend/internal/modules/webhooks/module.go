package webhooks

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/service"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// WebhookModule implements pluginkit.Module for the webhooks domain.
type WebhookModule struct {
	pluginkit.NoOpMethods
	svc      types.WebhookService
	registry pluginkit.ServiceRegistry
}

func NewModuleWithService(svc types.WebhookService) *WebhookModule {
	return &WebhookModule{
		svc: svc,
	}
}

type webhooksDeliveryPort struct {
	svc types.WebhookService
}

func (p webhooksDeliveryPort) StartDeliveryWorker(ctx context.Context) {
	if p.svc != nil {
		p.svc.StartDeliveryWorker(ctx)
	}
}

// Shutdown implements [pluginkit.Shutdowner]: it stops the delivery worker
// without waiting for the app-lifecycle context to be cancelled.
func (m *WebhookModule) Shutdown(_ context.Context) error {
	if m.svc != nil {
		m.svc.StopDeliveryWorker()
	}
	return nil
}

func init() {
	pluginkit.RegisterModule(webhooksManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "webhooks")
		svc := service.NewService(deps)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		mod := NewModuleWithService(svc)
		mod.registry = deps.Registry
		return mod
	})
}

func (m *WebhookModule) RegisterJobs(_ pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	// The webhooks plugin is wired, so its delivery worker must run: without
	// it every queued webhook would wait forever. A failed resolve panics so
	// the critical runner restarts the job and reports it unhealthy.
	registry := m.registry
	svc := m.svc
	register(pluginkit.BackgroundJobSpec{
		Name:     "webhook-delivery",
		Critical: true,
		Run: func(ctx context.Context) {
			if registry != nil {
				webhooksDelivery, err := pluginkit.ResolveCapability(ctx, registry, pluginkit.WebhooksDeliveryCapability)
				if err != nil {
					panic(fmt.Errorf("webhooks delivery capability: %w", err))
				}
				webhooksDelivery.StartDeliveryWorker(ctx)
				return
			}
			if svc != nil {
				svc.StartDeliveryWorker(ctx)
			}
		},
	})
}

func (m *WebhookModule) Name() string { return "webhooks" }

func (m *WebhookModule) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, "webhooks"), m.svc)
}

func (m *WebhookModule) RegisterSubscribers(bus *events.Bus) {
	m.svc.SubscribeToEventBus()
}

func (m *WebhookModule) RegisterRoutes(r any) {}

func (m *WebhookModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapWebhooksDelivery, webhooksDeliveryPort{svc: m.svc}),
	)
}
