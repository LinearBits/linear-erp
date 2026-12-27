package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	ticketingtypes "github.com/LinearBits/linear-erp/internal/modules/ticketing/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_redeemTicket(t *testing.T) {
	deps, repo := depstest.Stored(t, "IssuedTicket", map[string]any{
		"id": "it-1", "ticket_type_id": "tt-1", "event_id": "ev-1", "ticket_code": "ABC123", "status": "issued",
	})
	repo.Seed("Event", map[string]any{"id": "ev-1", "status": "active"})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	out, err := reg.Dispatch(context.Background(), "redeemTicket", json.RawMessage(`{"id":"it-1"}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok || m["status"] != "checked_in" || m["checked_in_at"] == nil {
		t.Fatalf("unexpected result: %#v", out)
	}
}

// A ticket for a cancelled or completed event stays issued but admits no one.
func TestRegisterFunctions_redeemTicketEventOver(t *testing.T) {
	deps, repo := depstest.Stored(t, "IssuedTicket",
		map[string]any{"id": "it-c", "ticket_type_id": "tt-1", "event_id": "ev-c", "ticket_code": "C", "status": "issued"},
		map[string]any{"id": "it-d", "ticket_type_id": "tt-1", "event_id": "ev-d", "ticket_code": "D", "status": "issued"},
	)
	repo.Seed("Event",
		map[string]any{"id": "ev-c", "status": "cancelled"},
		map[string]any{"id": "ev-d", "status": "completed"},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	for id, want := range map[string]string{"it-c": "cancelled", "it-d": "over"} {
		_, err := reg.Dispatch(context.Background(), "redeemTicket", json.RawMessage(`{"id":"`+id+`"}`))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err = %v, want %q", id, err, want)
		}
		row, _ := repo.Get(context.Background(), "IssuedTicket", id)
		if row["status"] != "issued" {
			t.Fatalf("%s: status = %v after a refused redeem", id, row["status"])
		}
	}
}

func TestRegisterFunctions_voidTicket(t *testing.T) {
	deps, _ := depstest.Stored(t, "IssuedTicket",
		map[string]any{"id": "it-1", "ticket_type_id": "tt-1", "event_id": "ev-1", "ticket_code": "A", "status": "issued"},
		map[string]any{"id": "it-2", "ticket_type_id": "tt-1", "event_id": "ev-1", "ticket_code": "B", "status": "checked_in"},
		map[string]any{"id": "it-3", "ticket_type_id": "tt-1", "event_id": "ev-1", "ticket_code": "C", "status": "voided", "voided": true},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	for _, tc := range []struct {
		payload string
		ok      bool
	}{
		{`{"id":"it-1"}`, false},
		{`{"id":"it-1","reason":"  "}`, false},
		{`{"id":"it-2","reason":"refund"}`, false},
		{`{"id":"it-3","reason":"refund"}`, false},
		{`{"id":"it-1","reason":"Customer asked for a refund"}`, true},
	} {
		out, err := reg.Dispatch(context.Background(), "voidTicket", json.RawMessage(tc.payload))
		if tc.ok != (err == nil) {
			t.Fatalf("%s: err = %v", tc.payload, err)
		}
		if tc.ok {
			if m, _ := out.(map[string]any); m["voided_at"] == nil {
				t.Fatalf("%s: unexpected result %#v", tc.payload, out)
			}
		}
	}
}

func TestVoidingATicketIsDescribed(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	for _, fn := range reg.LifecycleFunctions() {
		if fn.Name == "voidTicket" {
			if fn.Entity != "IssuedTicket" || fn.Verb != "void" || fn.ReasonKey != "reason" || !fn.ReasonRequired {
				t.Fatalf("described as %+v", fn)
			}
			return
		}
	}
	t.Fatal("no workflow step can void a ticket")
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := ticketingtypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
