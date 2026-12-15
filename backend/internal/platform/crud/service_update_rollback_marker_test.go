package crud

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Whether an update restores a revision is Rollback's to say. A caller-sent
// is_rollback / rollback_from_id is neither written, nor shown to hooks, nor
// returned (the returned row is what the ETag and the update event are built from).
func TestUpdate_RollbackMarkerComesFromRollbackOnly(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	var hookSawRollback []bool
	cs := NewCompositeService(EntityConfig{
		EntityName: "Product",
		BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			flag, _ := data["is_rollback"].(bool)
			hookSawRollback = append(hookSawRollback, flag)
			return nil
		},
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	if _, err := cs.Create(ctx, map[string]any{"id": "p1", "name": "Seeded"}); err != nil {
		t.Fatalf("seed create failed: %v", err)
	}
	result, err := cs.Update(ctx, "p1", map[string]any{"name": "Edited", "is_rollback": true, "rollback_from_id": "11111111-1111-4111-8111-111111111111"})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if len(hookSawRollback) != 1 || hookSawRollback[0] {
		t.Fatalf("a client-sent is_rollback reached the hook: %v", hookSawRollback)
	}
	for _, key := range []string{"is_rollback", "rollback_from_id"} {
		if _, ok := result[key]; ok {
			t.Errorf("%s is in the returned row", key)
		}
		if _, ok := repo.created["Product"][key]; ok {
			t.Errorf("%s was written to the record", key)
		}
	}

	// The same update made by Rollback is a restore for the hooks.
	if _, err := cs.Update(withRollbackSource(ctx, "rev-1"), "p1", map[string]any{"name": "Restored"}); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	if len(hookSawRollback) != 2 || !hookSawRollback[1] {
		t.Fatalf("the hook was not told about the restore: %v", hookSawRollback)
	}
	if _, ok := repo.created["Product"]["is_rollback"]; ok {
		t.Error("the restore wrote is_rollback to the record")
	}
}

// A validator normalises the status it checks; the stored value is the
// normalised one, as on create.
func TestUpdate_StoresTheNormalisedStatus(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cs := NewCompositeService(EntityConfig{
		EntityName: "Product",
		Validators: []Validator{CustomValidator{Fn: func(_ context.Context, data map[string]any) error {
			if status, ok := data["status"].(string); ok {
				data["status"] = strings.ToLower(strings.TrimSpace(status))
			}
			return nil
		}}},
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})
	if _, err := cs.Create(ctx, map[string]any{"id": "p2", "name": "Seeded", "status": "draft"}); err != nil {
		t.Fatalf("seed create failed: %v", err)
	}
	if _, err := cs.Update(ctx, "p2", map[string]any{"status": " ACTIVE "}); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if got := repo.created["Product"]["status"]; got != "active" {
		t.Fatalf("status stored as %q, want the validator's normalised value", got)
	}
}
