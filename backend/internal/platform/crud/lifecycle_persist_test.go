package crud

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestApplyEntityActionMarksLifecyclePersist(t *testing.T) {
	previous := DefaultRegistry()
	SetDefaultRegistryForTest(NewServiceRegistry())
	t.Cleanup(func() { SetDefaultRegistryForTest(previous) })

	repo := &stubCRUDRepo{created: map[string]map[string]any{
		"Event": {"id": "e1", "status": "draft", "name": "Summit"},
	}}
	bus := events.NewBus()
	var saw bool
	svc := NewCompositeService(EntityConfig{
		EntityName: "Event",
		BeforeUpdate: func(ctx context.Context, _ string, data map[string]any) error {
			saw = IsLifecyclePersist(ctx)
			if data["status"] == "published" && !saw {
				return apperr.Validation("publish goes through the event action")
			}
			return nil
		},
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})
	Register("Event", svc)

	if _, err := svc.Update(fixesCtx(), "e1", map[string]any{"status": "published"}); err == nil {
		t.Fatal("a generic save must not publish an event")
	}
	out, err := ApplyEntityAction(fixesCtx(), ApplyActionConfig{
		EntityName: "Event",
		Actions: map[string]ActionFunc{
			"publish": func(_ context.Context, data map[string]any) error {
				data["status"] = "published"
				return nil
			},
		},
	}, "e1", "publish")
	if err != nil {
		t.Fatalf("publish through the event action: %v", err)
	}
	if !saw || out["status"] != "published" {
		t.Fatalf("lifecycle persist saw=%v out=%v", saw, out["status"])
	}
}
