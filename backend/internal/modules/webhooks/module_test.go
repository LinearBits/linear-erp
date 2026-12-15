package webhooks

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestWebhookModule_Manifest(t *testing.T) {
	mod := NewModuleWithService(nil)
	manifest := mod.Manifest()
	if manifest.ID != "webhooks" {
		t.Fatalf("manifest ID=%q", manifest.ID)
	}
	if manifest.Title == "" || manifest.Version == "" {
		t.Fatal("manifest missing title or version")
	}
	if len(manifest.Functions) < 7 {
		t.Fatalf("expected webhook functions, got %d", len(manifest.Functions))
	}
}

func TestNewModule(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, EventBus: events.NewBus(), Config: testutil.Config()})
	mod := NewModuleWithService(service.NewService(deps))
	if mod == nil {
		t.Fatal("expected module")
	}
	if mod.Name() != "webhooks" {
		t.Fatalf("name=%q", mod.Name())
	}
}

func TestWebhookModule_RegisterHooks(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, EventBus: events.NewBus(), Config: testutil.Config()})
	svc := service.NewService(deps)
	mod := NewModuleWithService(svc)

	fnReg := functions.NewRegistry()
	mod.RegisterFunctions(fnReg)
	for _, fn := range []string{
		"registerWebhook", "listWebhooks", "updateWebhook", "deleteWebhook",
		"getWebhookLogs", "listDeadLetterLogs", "retryDeadLetter", "sendTestWebhook",
	} {
		if !fnReg.Has(fn) {
			t.Fatalf("function %q not registered", fn)
		}
	}

	bus := events.NewBus()
	mod.RegisterSubscribers(bus)

	capReg := pluginkit.NewServiceRegistry()
	mod.RegisterCapabilities(capReg, nil)
	if !capReg.Has(plugincaps.CapWebhooksDelivery) {
		t.Fatal("expected CapWebhooksDelivery registered")
	}
}

func TestWebhookModule_DeliveryPort_StartsWorker(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, EventBus: events.NewBus(), Config: testutil.Config()})
	svc := service.NewService(deps)
	mod := NewModuleWithService(svc)

	capReg := pluginkit.NewServiceRegistry()
	mod.RegisterCapabilities(capReg, nil)
	port, err := capReg.Get(context.Background(), plugincaps.CapWebhooksDelivery)
	if err != nil {
		t.Fatalf("get delivery port: %v", err)
	}
	type starter interface {
		StartDeliveryWorker(context.Context)
	}
	s, ok := port.(starter)
	if !ok {
		t.Fatalf("port type %T does not expose StartDeliveryWorker", port)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.StartDeliveryWorker(ctx)
	if err := mod.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}
