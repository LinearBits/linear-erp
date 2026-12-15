package crud

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A BeforeUpdate hook strips what its service manages itself (a customer's
// balances). The client's value for a removed key used to be written anyway.
func TestUpdate_KeyRemovedByBeforeUpdateIsNotWritten(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cs := NewCompositeService(EntityConfig{
		EntityName: "Product",
		BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			delete(data, "account_balance")
			return nil
		},
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	if _, err := cs.Create(ctx, map[string]any{"id": "p9", "name": "Seeded", "account_balance": 10.0}); err != nil {
		t.Fatalf("seed create failed: %v", err)
	}
	if _, err := cs.Update(ctx, "p9", map[string]any{"name": "Renamed", "account_balance": 9999.0}); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	stored := repo.created["Product"]
	if stored["name"] != "Renamed" {
		t.Fatalf("name = %v, want the patched value", stored["name"])
	}
	if stored["account_balance"] != 10.0 {
		t.Fatalf("account_balance = %v: the key the hook removed was written", stored["account_balance"])
	}
}
