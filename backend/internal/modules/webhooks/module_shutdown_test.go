package webhooks

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestWebhookModule_Shutdown_StopsDeliveryWorker asserts the
// pluginkit.Shutdowner contract at the module boundary: Shutdown must reach
// through to the service and stop its background delivery-worker goroutine
// so the module registry's shutdown sequence (module.go shutdownModules)
// does not race the DB pool closing underneath a still-polling worker.
func TestWebhookModule_Shutdown_StopsDeliveryWorker(t *testing.T) {
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{
		Registry: pluginkit.NewServiceRegistry(),
		EventBus: events.NewBus(),
		Config:   testutil.Config(),
	}))
	mod := NewModuleWithService(svc)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		svc.StartDeliveryWorker(context.Background())
	}()
	time.Sleep(20 * time.Millisecond)

	if err := mod.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("expected WebhookModule.Shutdown to stop the delivery worker goroutine")
	}
}

// TestWebhookModule_Shutdown_NilServiceIsNoop guards a degraded-boot path
// where NewModuleWithService receives a nil service — Shutdown must not
// panic during the shutdown sequence.
func TestWebhookModule_Shutdown_NilServiceIsNoop(t *testing.T) {
	mod := NewModuleWithService(nil)
	if err := mod.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown with nil service should be a no-op, got: %v", err)
	}
}
