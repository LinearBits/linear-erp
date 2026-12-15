package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestAuditWorkerStopBeforeStartIsDurable(t *testing.T) {
	repo := &stubWebhookRepo{}
	s := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	s.StopDeliveryWorker()
	s.StopDeliveryWorker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); s.StartDeliveryWorker(ctx) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stop was lost before worker selected the channel")
	}
}

func TestAuditDeliverySecretFailureRetainsOutboxRetry(t *testing.T) {
	repo := &stubWebhookRepo{}
	s := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	goodSecret, err := s.crypto.encrypt("valid-signing-secret")
	if err != nil {
		t.Fatal(err)
	}
	repo.listItems = []map[string]any{
		{"id": "bad", "url": "https://8.8.8.8/hook", "events": []string{"sale.created"}, "secret": secretCipherPrefix + "malformed"},
		{"id": "good", "url": "https://8.8.8.8/hook", "events": []string{"sale.created"}, "secret": goodSecret},
	}
	err = s.DeliverWebhook(context.Background(), "T1", "sale.created", map[string]any{"company_id": "C1", "event_id": "EV1"})
	if err == nil {
		t.Fatal("partial enqueue acknowledged an undeliverable hook")
	}
	if repo.QueueCreateCalls() != 1 {
		t.Fatal("a failed hook prevented the valid hook from being queued")
	}
}

func TestAuditRegistrationReturnsCanonicalEvents(t *testing.T) {
	repo := &stubWebhookRepo{}
	s := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "T1", CompanyID: "C1"})
	rec, err := s.RegisterWebhook(ctx, types.RegisterWebhookRequest{TenantID: "T1", CompanyID: "C1", URL: "https://8.8.8.8/hook", Secret: "valid-signing-secret", Events: []string{" sale.created ", "sale.created"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rec.Events, []string{"sale.created"}) {
		t.Fatalf("response events differ from persisted subscription: %v", rec.Events)
	}
	if rec.Secret != maskedWebhookSecret {
		t.Fatalf("secret marker = %q", rec.Secret)
	}
}
