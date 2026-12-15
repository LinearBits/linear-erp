package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// These tests drive openPosSession and the sessionOperations actions through
// functions.Registry.Dispatch, the way the terminal calls them.

// newSessionOpsRegistry builds a POS service over a MockEntityRepository with
// two registers and two employees (emp-1 is test-user, emp-2 is other-user),
// registers the module functions, and returns the registry plus a context for
// test-user with the given role.
func newSessionOpsRegistry(t *testing.T, role string) (*functions.Registry, context.Context, *testutil.MockEntityRepository) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "name": "Front", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Register", map[string]any{"id": "reg-other", "name": "Back", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Employee", map[string]any{"id": "emp-1", "user_id": "test-user", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"})
	repo.Seed("Employee", map[string]any{"id": "emp-2", "user_id": "other-user", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"})
	deps := POSTestDeps(crud.NewCRUDPort(repo))
	svc := NewService(deps, testPOSRepo(repo))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc, deps)
	return reg, userCtx("test-user", role), repo
}

func userCtx(userID, role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role})
}

func dispatchMap(t *testing.T, reg *functions.Registry, ctx context.Context, name string, payload map[string]any) (map[string]any, error) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	result, err := reg.Dispatch(ctx, name, json.RawMessage(raw))
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	return m, nil
}

func openTestSession(t *testing.T, reg *functions.Registry, ctx context.Context, cashierID string, opening float64) string {
	t.Helper()
	out, err := dispatchMap(t, reg, ctx, "openPosSession", map[string]any{
		"register_id": "reg-1", "cashier_id": cashierID, "opening_balance": opening,
		"session_data": map[string]any{"notes": "Test"},
	})
	if err != nil {
		t.Fatalf("open session: %v", err)
	}
	session, _ := out["session"].(map[string]any)
	id, _ := session["id"].(string)
	if id == "" || session["status"] != "open" || session["cashier_id"] != cashierID {
		t.Fatalf("opened session = %v", session)
	}
	return id
}

func TestSessionOperations_OpenAndClose(t *testing.T) {
	reg, ctx, _ := newSessionOpsRegistry(t, "admin")
	id := openTestSession(t, reg, ctx, "emp-1", 100)

	// Blind close: a drawer holding a 100 float cannot close uncounted.
	if _, err := dispatchMap(t, reg, ctx, "sessionOperations", map[string]any{"action": "close_session", "session_id": id}); err == nil {
		t.Fatal("expected close without a counted closing_balance to be rejected")
	}
	out, err := dispatchMap(t, reg, ctx, "sessionOperations", map[string]any{
		"action": "close_session", "session_id": id, "session_update": map[string]any{"closing_balance": 100},
	})
	if err != nil {
		t.Fatalf("close session: %v", err)
	}
	if closed, _ := out["session"].(map[string]any); closed["status"] != "closed" {
		t.Fatalf("expected status closed after close, got %v", closed["status"])
	}
}

func TestSessionOperations_Heartbeat(t *testing.T) {
	tests := []struct {
		name    string
		caller  string
		role    string
		wantErr bool
	}{
		{name: "owner", caller: "test-user", role: "cashier"},
		{name: "other cashier", caller: "other-user", role: "cashier", wantErr: true},
		{name: "manager of another cashier", caller: "other-user", role: "admin"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reg, ctx, _ := newSessionOpsRegistry(t, "cashier")
			id := openTestSession(t, reg, ctx, "emp-1", 50)
			out, err := dispatchMap(t, reg, userCtx(tc.caller, tc.role), "sessionOperations", map[string]any{"action": "heartbeat", "session_id": id})
			if tc.wantErr {
				if !apperr.IsForbidden(err) {
					t.Fatalf("heartbeat = %v, want forbidden", err)
				}
				return
			}
			if err != nil || out["active"] != true || out["session_status"] != "open" {
				t.Fatalf("heartbeat = %v, %v", out, err)
			}
		})
	}
}

func TestSessionOperations_GetOpenSessionsAndSummary(t *testing.T) {
	reg, ctx, _ := newSessionOpsRegistry(t, "admin")
	id := openTestSession(t, reg, ctx, "emp-1", 100)

	out, err := dispatchMap(t, reg, ctx, "sessionOperations", map[string]any{"action": "get_open_sessions", "register_id": "reg-1"})
	if err != nil {
		t.Fatalf("get_open_sessions: %v", err)
	}
	if sessions, _ := out["sessions"].([]any); len(sessions) != 1 {
		t.Fatalf("sessions = %v", out)
	}
	out, err = dispatchMap(t, reg, ctx, "sessionOperations", map[string]any{"action": "get_session_summary", "session_id": id})
	if err != nil {
		t.Fatalf("get_session_summary: %v", err)
	}
	if summary, _ := out["summary"].(map[string]any); summary["expected_cash"] != 100.0 {
		t.Fatalf("summary = %v", out["summary"])
	}
}

// One way to name an operation: the action key with the terminal's names.
func TestSessionOperations_RejectsRetiredNames(t *testing.T) {
	reg, ctx, _ := newSessionOpsRegistry(t, "admin")
	for _, payload := range []map[string]any{
		{"operation": "get_open_sessions", "register_id": "reg-1"},
		{"action": "open", "register_id": "reg-1"},
		{"action": "open_session", "register_id": "reg-1"},
		{"action": "close", "session_id": "s"},
		{"action": "update_register", "register_id": "reg-1"},
	} {
		if _, err := dispatchMap(t, reg, ctx, "sessionOperations", payload); !apperr.IsBadRequest(err) {
			t.Errorf("%v: err = %v, want invalid action", payload, err)
		}
	}
	for _, name := range []string{"get_open_sessions", "get_session", "heartbeat", "open_session", "update_session", "update_register", "heartbeatSession"} {
		if _, err := reg.Dispatch(ctx, name, json.RawMessage(`{}`)); err == nil {
			t.Errorf("retired function %q is still registered", name)
		}
	}
}

func TestPOSFunctions_GetSessionsFromRegistry(t *testing.T) {
	reg, ctx, repo := newSessionOpsRegistry(t, "cashier")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-hb", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-1", "status": "open", "cashier_id": "emp-1",
	})
	payload, _ := json.Marshal(map[string]any{"register_id": "reg-1"})
	out, err := reg.Dispatch(ctx, "getSessions", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestPOSFunctions_RecordPosProductClickFromRegistry(t *testing.T) {
	reg, ctx, _ := newSessionOpsRegistry(t, "admin")
	payload, _ := json.Marshal(map[string]any{"product_id": "p1"})
	out, err := reg.Dispatch(ctx, "recordPosProductClick", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}
