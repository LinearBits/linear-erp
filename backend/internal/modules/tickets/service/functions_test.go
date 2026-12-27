package service

import (
	"context"
	"encoding/json"
	"testing"

	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// dispatchTicket runs fn with payload on stored ticket "t-1".
func dispatchTicket(t *testing.T, stored map[string]any, fn string, payload map[string]any) (map[string]any, error) {
	t.Helper()
	stored["id"] = "t-1"
	deps, _ := depstest.Stored(t, "Ticket", stored)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	body := map[string]any{"id": "t-1"}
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

func TestRegisterFunctions_escalateTicket(t *testing.T) {
	m, err := dispatchTicket(t, map[string]any{"subject": "Login issue", "status": "open", "priority": "normal"}, "escalateTicket", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "pending" || m["priority"] != "high" {
		t.Fatalf("unexpected result: %#v", m)
	}
}

func TestRegisterFunctions_escalateTicket_rejectsClosed(t *testing.T) {
	if _, err := dispatchTicket(t, map[string]any{"subject": "Done", "status": "closed"}, "escalateTicket", nil); err == nil {
		t.Fatal("expected validation error for closed ticket")
	}
}

func TestRegisterFunctions_closeTicket(t *testing.T) {
	m, err := dispatchTicket(t, map[string]any{"subject": "Billing", "status": "open"}, "closeTicket",
		map[string]any{"resolution": "Refund issued"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "closed" || m["resolution"] != "Refund issued" {
		t.Fatalf("unexpected result: %#v", m)
	}
}

// Escalate and close persist through the entity service that runs
// NormalizeTicketUpdate. A normalizer that rejects every status blocks the
// lifecycle the functions exist to perform.
func TestEscalateAndClosePersistThroughNormalizer(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Ticket", map[string]any{
		"id": "t-1", "subject": "Login issue", "status": "open", "priority": "normal",
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)})
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	crud.RegisterConfiguredEntity(
		crud.EntityConfigWithNormalizers("Ticket", "tickets", NormalizeTicketCreate, NormalizeTicketUpdate),
		deps,
	)

	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	escalate, _ := json.Marshal(map[string]any{"id": "t-1"})
	if _, err := reg.Dispatch(context.Background(), "escalateTicket", escalate); err != nil {
		t.Fatalf("escalate: %v", err)
	}
	closeBody, _ := json.Marshal(map[string]any{"id": "t-1", "resolution": "Password reset sent"})
	if _, err := reg.Dispatch(context.Background(), "closeTicket", closeBody); err != nil {
		t.Fatalf("close: %v", err)
	}
	rows, _, err := repo.List(context.Background(), "Ticket", map[string]any{"id": "t-1"}, 1, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored ticket: rows=%v err=%v", rows, err)
	}
	if rows[0]["status"] != "closed" || rows[0]["resolution"] != "Password reset sent" || rows[0]["resolved_at"] == nil {
		t.Fatalf("stored %#v", rows[0])
	}
	if rows[0]["priority"] != "high" {
		t.Fatalf("priority = %v, want high after escalate", rows[0]["priority"])
	}
}

func TestSendingAReplyAgainIsDescribed(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	for _, fn := range reg.LifecycleFunctions() {
		if fn.Name == "resendTicketReply" {
			if fn.Entity != "TicketComment" || fn.Verb != "resend_reply" {
				t.Fatalf("described as %+v", fn)
			}
			return
		}
	}
	t.Fatal("no workflow step can send a reply again")
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := ticketstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

// A ticket resolves from its stored status: a closed ticket stays closed.
func TestRegisterFunctions_resolveTicket(t *testing.T) {
	for _, tc := range []struct {
		stored, want string
		wantErr      bool
	}{
		{"open", "resolved", false},
		{"closed", "closed", true},
	} {
		t.Run(tc.stored, func(t *testing.T) {
			deps, repo := depstest.Stored(t, "Ticket", map[string]any{
				"id": "t-1", "subject": "Login", "status": tc.stored,
			})
			reg := functions.NewRegistry()
			RegisterFunctions(reg, New(deps))
			raw, _ := json.Marshal(closeTicketPayload{ID: "t-1", Resolution: "Password reset sent"})
			if _, err := reg.Dispatch(context.Background(), "resolveTicket", raw); (err != nil) != tc.wantErr {
				t.Fatalf("stored=%s err=%v wantErr=%v", tc.stored, err, tc.wantErr)
			}
			rows, _, _ := repo.List(context.Background(), "Ticket", map[string]any{"id": "t-1"}, 1, 0)
			if len(rows) != 1 || rows[0]["status"] != tc.want {
				t.Fatalf("stored=%s: got %#v want status %s", tc.stored, rows, tc.want)
			}
		})
	}
}

// Closing a resolved ticket keeps the time it was resolved; closing an open
// one stamps it.
func TestRegisterFunctions_closeTicketKeepsResolvedAt(t *testing.T) {
	const resolvedAt = "2026-09-01T08:00:00Z"
	for _, tc := range []struct {
		name   string
		stored map[string]any
		kept   bool
	}{
		{"resolved", map[string]any{"id": "t-1", "subject": "Login", "status": "resolved", "resolved_at": resolvedAt}, true},
		{"open", map[string]any{"id": "t-1", "subject": "Login", "status": "open"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps, repo := depstest.Stored(t, "Ticket", tc.stored)
			reg := functions.NewRegistry()
			RegisterFunctions(reg, New(deps))
			raw, _ := json.Marshal(closeTicketPayload{ID: "t-1"})
			if _, err := reg.Dispatch(context.Background(), "closeTicket", raw); err != nil {
				t.Fatalf("close: %v", err)
			}
			rows, _, _ := repo.List(context.Background(), "Ticket", map[string]any{"id": "t-1"}, 1, 0)
			if len(rows) != 1 || rows[0]["status"] != "closed" || rows[0]["resolved_at"] == nil ||
				(rows[0]["resolved_at"] == resolvedAt) != tc.kept {
				t.Fatalf("stored %#v", rows)
			}
		})
	}
}
