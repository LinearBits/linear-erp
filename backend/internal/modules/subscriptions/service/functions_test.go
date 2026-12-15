package service

import (
	"context"
	"encoding/json"
	"testing"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_activateSubscription(t *testing.T) {
	deps, _ := depstest.Stored(t, "CustomerSubscription", map[string]any{
		"id": "sub-1", "customer_id": "cust-1", "billing_cycle": "monthly", "amount": 29.99, "status": "pending",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	out, err := reg.Dispatch(context.Background(), "activateSubscription", json.RawMessage(`{"id":"sub-1"}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok || m["status"] != "active" || m["started_at"] == nil {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := subscriptionstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

func TestRegisterFunctions_cancelSubscription(t *testing.T) {
	cases := []struct {
		name       string
		stored     string
		wantErr    bool
		wantStored string
	}{
		{"active cancels", "active", false, "cancelled"},
		{"paused cancels", "paused", false, "cancelled"},
		{"already cancelled", "cancelled", true, "cancelled"},
		{"pending cannot cancel", "pending", true, "pending"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("CustomerSubscription", map[string]any{
				"id": "sub-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
				"billing_cycle": "monthly", "amount": 10.0, "status": tc.stored,
			})
			reg := pluginkit.NewServiceRegistry()
			fnReg := functions.NewRegistry()
			RegisterFunctions(fnReg, New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg, TxMgr: testutil.NoOpTxManager{}})))
			raw, _ := json.Marshal(cancelSubscriptionPayload{ID: "sub-1", Reason: "Customer request"})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			_, err := fnReg.Dispatch(ctx, "cancelSubscription", raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			rows, _, _ := mock.List(ctx, "CustomerSubscription", map[string]any{"id": "sub-1"}, 1, 0)
			if len(rows) != 1 || rows[0]["status"] != tc.wantStored {
				t.Fatalf("stored = %#v, want status %s", rows, tc.wantStored)
			}
			if !tc.wantErr && (rows[0]["cancel_reason"] != "Customer request" || rows[0]["cancelled_at"] == nil) {
				t.Fatalf("cancel metadata not persisted: %#v", rows[0])
			}
		})
	}
}
