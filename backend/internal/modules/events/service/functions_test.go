package service

import (
	"context"
	"encoding/json"
	"testing"

	eventstypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// dispatchEvent runs fn with payload on a stored event "e-1" in status.
func dispatchEvent(t *testing.T, status, fn string, payload map[string]any) (map[string]any, error) {
	t.Helper()
	deps, _ := depstest.Stored(t, "Event", map[string]any{
		"id": "e-1", "name": "Annual Summit", "starts_at": "2026-08-01T10:00:00Z", "status": status,
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	body := map[string]any{"id": "e-1"}
	for k, v := range payload {
		body[k] = v
	}
	raw, _ := json.Marshal(body)
	out, err := reg.Dispatch(context.Background(), fn, raw)
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func TestRegisterFunctions_publishEvent(t *testing.T) {
	out, err := dispatchEvent(t, "draft", "publishEvent", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out["status"] != "published" {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestRegisterFunctions_cancelEvent_rejectsCompleted(t *testing.T) {
	if _, err := dispatchEvent(t, "completed", "cancelEvent", map[string]any{"reason": "Weather"}); err == nil {
		t.Fatal("expected validation error for completed event")
	}
}

func TestRegisterFunctions_cancelEvent(t *testing.T) {
	out, err := dispatchEvent(t, "published", "cancelEvent", map[string]any{"reason": "Venue unavailable"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out["status"] != "cancelled" || out["cancel_reason"] != "Venue unavailable" {
		t.Fatalf("unexpected result: %#v", out)
	}
}

// Completing writes only columns the events table has: a completed_at stamp
// was refused by the repository as an unknown field, so no event could be
// completed.
func TestRegisterFunctions_completeEvent(t *testing.T) {
	out, err := dispatchEvent(t, "active", "completeEvent", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if _, stamped := out["completed_at"]; out["status"] != "completed" || stamped {
		t.Fatalf("unexpected result: %#v", out)
	}
	if _, err := dispatchEvent(t, "published", "completeEvent", nil); err == nil {
		t.Fatal("expected only an active event to complete")
	}
}

// Publish and cancel persist through the entity service that runs
// NormalizeEventUpdate. A normalizer that rejects every status blocks the
// lifecycle the functions exist to perform.
func TestPublishAndCancelPersistThroughNormalizer(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Event", map[string]any{
		"id": "e-1", "name": "Annual Summit", "starts_at": "2026-08-01T10:00:00Z", "status": "draft",
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)})
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	crud.RegisterConfiguredEntity(
		crud.EntityConfigWithNormalizers("Event", "events", NormalizeEventCreate, NormalizeEventUpdate),
		deps,
	)

	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	publish, _ := json.Marshal(map[string]any{"id": "e-1"})
	if _, err := reg.Dispatch(context.Background(), "publishEvent", publish); err != nil {
		t.Fatalf("publish: %v", err)
	}
	cancel, _ := json.Marshal(map[string]any{"id": "e-1", "reason": "Venue unavailable"})
	if _, err := reg.Dispatch(context.Background(), "cancelEvent", cancel); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	rows, _, err := repo.List(context.Background(), "Event", map[string]any{"id": "e-1"}, 1, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored event: rows=%v err=%v", rows, err)
	}
	if rows[0]["status"] != "cancelled" || rows[0]["cancel_reason"] != "Venue unavailable" {
		t.Fatalf("stored %#v", rows[0])
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := eventstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
