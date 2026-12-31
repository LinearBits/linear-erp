package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	reservationstypes "github.com/LinearBits/linear-erp/internal/modules/reservations/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_confirmReservation(t *testing.T) {
	deps, _ := depstest.Stored(t, "Reservation", map[string]any{
		"id": "r-1", "reservation_time": "2026-07-01T19:00:00Z", "party_size": 4, "status": "scheduled",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	out, err := reg.Dispatch(context.Background(), "confirmReservation", json.RawMessage(`{"id":"r-1"}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok || m["status"] != "confirmed" {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestWaivingADepositIsDescribed(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	for _, fn := range reg.LifecycleFunctions() {
		if fn.Name == "waiveReservationDeposit" {
			if fn.Entity != "Reservation" || fn.Verb != "waive_deposit" || fn.ReasonKey != "reason" || !fn.ReasonRequired {
				t.Fatalf("described as %+v", fn)
			}
			return
		}
	}
	t.Fatal("no workflow step can waive a deposit")
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := reservationstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

// Cancelling a stored reservation saves the cancellation.
func TestRegisterFunctions_cancelReservation(t *testing.T) {
	deps, repo := depstest.Stored(t, "Reservation", map[string]any{
		"id": "r-1", "reservation_time": "2026-07-01T19:00:00Z", "party_size": 2, "status": "confirmed",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	raw, _ := json.Marshal(cancelReservationPayload{ID: "r-1", Reason: "Guest request"})
	if _, err := reg.Dispatch(context.Background(), "cancelReservation", raw); err != nil {
		t.Fatal(err)
	}
	rows, _, _ := repo.List(context.Background(), "Reservation", map[string]any{"id": "r-1"}, 1, 0)
	if len(rows) != 1 || rows[0]["status"] != "cancelled" || rows[0]["cancellation_reason"] != "Guest request" {
		t.Fatalf("stored = %#v", rows)
	}
}

func TestRegisterFunctions_markReservationNoShow(t *testing.T) {
	deps, repo := depstest.Stored(t, "Reservation", map[string]any{
		"id": "r-1", "reservation_time": "2026-07-01T19:00:00Z", "party_size": 2, "status": "confirmed",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	if _, err := reg.Dispatch(context.Background(), "markReservationNoShow", json.RawMessage(`{"id":"r-1"}`)); err != nil {
		t.Fatal(err)
	}
	rows, _, _ := repo.List(context.Background(), "Reservation", map[string]any{"id": "r-1"}, 1, 0)
	if len(rows) != 1 || rows[0]["status"] != "no_show" {
		t.Fatalf("stored = %#v", rows)
	}
}

func TestRegisterFunctions_markReservationNoShowRefusesFutureReservation(t *testing.T) {
	deps, repo := depstest.Stored(t, "Reservation", map[string]any{
		"id": "r-1", "reservation_time": "2026-07-01T19:00:00Z", "party_size": 2, "status": "confirmed",
	})
	deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 7, 1, 18, 0, 0, 0, time.UTC)}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	if _, err := reg.Dispatch(context.Background(), "markReservationNoShow", json.RawMessage(`{"id":"r-1"}`)); err == nil {
		t.Fatal("a reservation that has not started was marked no-show")
	}
	rows, _, _ := repo.List(context.Background(), "Reservation", map[string]any{"id": "r-1"}, 1, 0)
	if len(rows) != 1 || rows[0]["status"] != "confirmed" {
		t.Fatalf("stored = %#v", rows)
	}
}

func TestDepositMoveIDIsDeterministic(t *testing.T) {
	first := depositMoveID("res-1", "undoReservationDeposit:key-1")
	replay := depositMoveID("res-1", "undoReservationDeposit:key-1")
	otherKey := depositMoveID("res-1", "undoReservationDeposit:key-2")
	otherAction := depositMoveID("res-1", "takeReservationDeposit:key-1")
	otherRes := depositMoveID("res-2", "undoReservationDeposit:key-1")
	if first == "" || first != replay {
		t.Fatalf("expected deterministic move ID, got %q and %q", first, replay)
	}
	for _, diff := range []string{otherKey, otherAction, otherRes} {
		if diff == first {
			t.Fatalf("expected distinct move ID, collided on %q", first)
		}
	}
}
