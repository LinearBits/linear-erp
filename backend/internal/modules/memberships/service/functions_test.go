package service

import (
	"context"
	"encoding/json"
	"testing"

	membershipstypes "github.com/LinearBits/linear-erp/internal/modules/memberships/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// dispatchMember runs fn with payload on a stored member "m-1" in status.
func dispatchMember(t *testing.T, status, fn string, payload map[string]any) (map[string]any, error) {
	t.Helper()
	deps, _ := depstest.Stored(t, "Member", map[string]any{"id": "m-1", "customer_id": "cust-1", "status": status})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	body := map[string]any{"id": "m-1"}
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

func TestRegisterFunctions_activateMembership(t *testing.T) {
	out, err := dispatchMember(t, "inactive", "activateMembership", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out["status"] != "active" {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestRegisterFunctions_activateMembership_rejectsActive(t *testing.T) {
	if _, err := dispatchMember(t, "active", "activateMembership", nil); err == nil {
		t.Fatal("expected validation error for already active membership")
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := membershipstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

func TestRegisterFunctions_suspendMembership(t *testing.T) {
	for _, tc := range []struct {
		stored, want string
		wantErr      bool
	}{
		{"active", "suspended", false},
		{"inactive", "inactive", true},
	} {
		mock := testutil.NewMockEntityRepository()
		mock.Seed("Member", map[string]any{"id": "m-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "status": tc.stored})
		reg := pluginkit.NewServiceRegistry()
		fnReg := functions.NewRegistry()
		RegisterFunctions(fnReg, New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg, TxMgr: testutil.NoOpTxManager{}})))
		raw, _ := json.Marshal(suspendMembershipPayload{ID: "m-1", Reason: "Payment overdue"})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
		if _, err := fnReg.Dispatch(ctx, "suspendMembership", json.RawMessage(`{"id":"m-1"}`)); err == nil {
			t.Fatalf("stored=%s: suspended without a reason", tc.stored)
		}
		if _, err := fnReg.Dispatch(ctx, "suspendMembership", raw); (err != nil) != tc.wantErr {
			t.Fatalf("stored=%s err=%v wantErr=%v", tc.stored, err, tc.wantErr)
		}
		rows, _, _ := mock.List(ctx, "Member", map[string]any{"id": "m-1"}, 1, 0)
		if len(rows) != 1 || rows[0]["status"] != tc.want {
			t.Fatalf("stored=%s: got %#v want status %s", tc.stored, rows, tc.want)
		}
		if !tc.wantErr && rows[0]["suspension_reason"] != "Payment overdue" {
			t.Fatalf("reason not persisted: %#v", rows[0])
		}
	}
}

// A member is created active and only suspendMembership moves it: lifting a
// suspension is activateMembership from "suspended".
func TestRegisterFunctions_activateMembership_liftsASuspension(t *testing.T) {
	out, err := dispatchMember(t, "suspended", "activateMembership", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out["status"] != "active" {
		t.Fatalf("unexpected result: %#v", out)
	}
}
