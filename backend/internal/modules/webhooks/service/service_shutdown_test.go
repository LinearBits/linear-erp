package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// TestDefaultWebhookService_StopDeliveryWorker_DrainsWorkerGoroutine asserts
// the pluginkit.Shutdowner contract for webhooks (via WebhookModule.Shutdown):
// StopDeliveryWorker must cause the goroutine started by StartDeliveryWorker
// to exit, so shutdown does not race the delivery worker against DB pool
// closure.
func TestDefaultWebhookService_StopDeliveryWorker_DrainsWorkerGoroutine(t *testing.T) {
	bus := events.NewBus()
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, bus)).(*DefaultWebhookService)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		svc.StartDeliveryWorker(context.Background())
	}()

	// Give the worker goroutine time to reach its select loop before
	// signalling stop — StopDeliveryWorker is a best-effort, non-blocking
	// send and would otherwise race the goroutine scheduler.
	time.Sleep(20 * time.Millisecond)
	svc.StopDeliveryWorker()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("expected delivery worker goroutine to stop after StopDeliveryWorker()")
	}
}

// TestDefaultWebhookService_StopDeliveryWorker_IdempotentWithoutRunningWorker
// guards the documented no-op behavior: calling StopDeliveryWorker when no
// worker goroutine is running (or it already stopped) must not block or
// panic — module Shutdown calls it unconditionally regardless of whether
// StartBackground ever ran.
func TestDefaultWebhookService_StopDeliveryWorker_IdempotentWithoutRunningWorker(t *testing.T) {
	bus := events.NewBus()
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, bus)).(*DefaultWebhookService)

	done := make(chan struct{})
	go func() {
		svc.StopDeliveryWorker()
		svc.StopDeliveryWorker()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("StopDeliveryWorker should not block when no worker is running")
	}
}
