package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestIdempotencyRecordRefusesGenericWrites(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	records := newIdempotencyRecordService(deps)
	ctx := context.Background()
	payload := map[string]any{"key": "settle-1", "sale_id": "payment-1", "response_payload": map[string]any{"replayed": true}}
	if _, err := records.Create(ctx, payload); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := records.Update(ctx, "rec-1", payload); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := records.Delete(ctx, "rec-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	rows, _, err := repo.List(ctx, "IdempotencyRecord", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("records stored = %d, want 0", len(rows))
	}
}
