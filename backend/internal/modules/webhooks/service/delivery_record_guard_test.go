package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

func TestDeliveryRecordsRefuseGenericWrites(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := context.Background()
	for _, record := range []crud.Service{svc.Logs(), svc.DeliveryQueue()} {
		if _, err := record.Create(ctx, map[string]any{"secret": "raw-secret-0123456789", "url": "https://evil.example"}); err == nil {
			t.Fatal("a generic create must be refused")
		}
		if _, err := record.Update(ctx, "row-1", map[string]any{"secret": "raw-secret-0123456789"}); err == nil {
			t.Fatal("a generic update must be refused")
		}
		if err := record.Delete(ctx, "row-1"); err == nil {
			t.Fatal("a generic delete must be refused")
		}
	}
	if repo.createCalls != 0 || repo.updateCalls != 0 {
		t.Fatalf("writes = create %d update %d, want none", repo.createCalls, repo.updateCalls)
	}
}
