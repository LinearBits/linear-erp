package service

import (
	"context"
	"encoding/json"
	"testing"

	supporttypes "github.com/LinearBits/linear-erp/internal/modules/support/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// dispatchCase runs fn with payload on stored support case "c-1".
func dispatchCase(t *testing.T, stored map[string]any, fn string, payload map[string]any) (map[string]any, error) {
	t.Helper()
	stored["id"] = "c-1"
	deps, _ := depstest.Stored(t, "SupportCase", stored)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	body := map[string]any{"id": "c-1"}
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

func TestRegisterFunctions_escalateSupportCase(t *testing.T) {
	m, err := dispatchCase(t, map[string]any{"subject": "Login issue", "status": "open", "priority": "normal"}, "escalateSupportCase", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "pending" || m["priority"] != "high" {
		t.Fatalf("unexpected result: %#v", m)
	}
}

func TestRegisterFunctions_escalateSupportCase_rejectsClosed(t *testing.T) {
	if _, err := dispatchCase(t, map[string]any{"subject": "Done", "status": "closed"}, "escalateSupportCase", nil); err == nil {
		t.Fatal("expected validation error for closed case")
	}
}

func TestRegisterFunctions_resolveSupportCase(t *testing.T) {
	m, err := dispatchCase(t, map[string]any{"subject": "Billing", "status": "open"}, "resolveSupportCase",
		map[string]any{"resolution": "Password reset sent"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "resolved" || m["resolution"] != "Password reset sent" || m["resolved_at"] == nil {
		t.Fatalf("unexpected result: %#v", m)
	}
}

func TestRegisterFunctions_closeSupportCase(t *testing.T) {
	m, err := dispatchCase(t, map[string]any{"subject": "Billing", "status": "open"}, "closeSupportCase",
		map[string]any{"resolution": "Refund issued"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "closed" || m["resolution"] != "Refund issued" {
		t.Fatalf("unexpected result: %#v", m)
	}
}

// Closing a resolved case keeps the time it was resolved; closing an open one
// stamps it.
func TestRegisterFunctions_closeSupportCaseKeepsResolvedAt(t *testing.T) {
	const resolvedAt = "2026-09-01T08:00:00Z"
	m, err := dispatchCase(t, map[string]any{"subject": "Billing", "status": "resolved", "resolved_at": resolvedAt}, "closeSupportCase", nil)
	if err != nil || m["status"] != "closed" || m["resolved_at"] != resolvedAt {
		t.Fatalf("closing a resolved case: %#v, err %v", m, err)
	}
	m, err = dispatchCase(t, map[string]any{"subject": "Billing", "status": "open"}, "closeSupportCase", nil)
	if err != nil || m["status"] != "closed" || m["resolved_at"] == nil {
		t.Fatalf("closing an open case: %#v, err %v", m, err)
	}
}

// Escalate and close persist through the entity service that runs
// NormalizeSupportCaseUpdate. A normalizer that rejects every status blocks
// the lifecycle the functions exist to perform.
func TestEscalateAndClosePersistThroughNormalizer(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("SupportCase", map[string]any{
		"id": "c-1", "subject": "Login issue", "status": "open", "priority": "normal",
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)})
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	crud.RegisterConfiguredEntity(
		crud.EntityConfigWithNormalizers("SupportCase", "support", NormalizeSupportCaseCreate, NormalizeSupportCaseUpdate),
		deps,
	)

	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	escalate, _ := json.Marshal(map[string]any{"id": "c-1"})
	if _, err := reg.Dispatch(context.Background(), "escalateSupportCase", escalate); err != nil {
		t.Fatalf("escalate: %v", err)
	}
	closeBody, _ := json.Marshal(map[string]any{"id": "c-1", "resolution": "Password reset sent"})
	if _, err := reg.Dispatch(context.Background(), "closeSupportCase", closeBody); err != nil {
		t.Fatalf("close: %v", err)
	}
	rows, _, err := repo.List(context.Background(), "SupportCase", map[string]any{"id": "c-1"}, 1, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored case: rows=%v err=%v", rows, err)
	}
	if rows[0]["status"] != "closed" || rows[0]["resolution"] != "Password reset sent" || rows[0]["resolved_at"] == nil {
		t.Fatalf("stored %#v", rows[0])
	}
	if rows[0]["priority"] != "high" {
		t.Fatalf("priority = %v, want high after escalate", rows[0]["priority"])
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := supporttypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
