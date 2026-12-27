package commands

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type stubCheckoutPort struct {
	called  bool
	payload json.RawMessage
}

func (s *stubCheckoutPort) ProcessSaleTransaction(ctx context.Context, payload json.RawMessage) (any, error) {
	s.called = true
	s.payload = payload
	return &types.ProcessSaleResponse{Success: true}, nil
}

func (s *stubCheckoutPort) VoidSale(ctx context.Context, payload json.RawMessage) (any, error) {
	s.called = true
	s.payload = payload
	return &types.VoidSaleResponse{Success: true}, nil
}

func (s *stubCheckoutPort) SettleCustomerDue(ctx context.Context, payload json.RawMessage) (any, error) {
	s.called = true
	s.payload = payload
	return &types.SettleCustomerDueResponse{Success: true}, nil
}

func testRegistryWithCheckout(port plugincaps.SalesCheckoutPort) pluginkit.ServiceRegistry {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapSalesCheckout, port)
	return reg
}

func TestAttachToRegistry_ProcessSaleTransaction(t *testing.T) {
	bus := NewBus(nil)
	checkout := &stubCheckoutPort{}
	WireBus(bus, WireDeps{Registry: testRegistryWithCheckout(checkout)})

	reg := functions.NewRegistry()
	AttachToRegistry(reg, bus)

	// The whole payload reaches the sales module, including fields the command
	// itself does not decode (coupon, serials).
	payload := json.RawMessage(`{"tenant_id":"t1","company_id":"c1","coupon_code":"SAVE5",` +
		`"items":[{"product_id":"p1","quantity":1,"serial_numbers":["SN1"]}]}`)
	_, err := reg.Dispatch(context.Background(), "processSaleTransaction", payload)
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if !checkout.called {
		t.Fatal("expected checkout port to be called via command bus")
	}
	if string(checkout.payload) != string(payload) {
		t.Fatalf("payload = %s, want %s", checkout.payload, payload)
	}
}

func TestAttachToRegistry_ProcessVoidTransaction(t *testing.T) {
	bus := NewBus(nil)
	checkout := &stubCheckoutPort{}
	WireBus(bus, WireDeps{Registry: testRegistryWithCheckout(checkout)})

	reg := functions.NewRegistry()
	AttachToRegistry(reg, bus)

	payload := json.RawMessage(`{"sale_id":"sale-1","reason":"test"}`)
	_, err := reg.Dispatch(context.Background(), "processVoidTransaction", payload)
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if !checkout.called {
		t.Fatal("expected checkout.VoidSale to be called via command bus")
	}
}

func TestAttachToRegistry_SettleCustomerDue(t *testing.T) {
	bus := NewBus(nil)
	checkout := &stubCheckoutPort{}
	WireBus(bus, WireDeps{Registry: testRegistryWithCheckout(checkout)})

	reg := functions.NewRegistry()
	AttachToRegistry(reg, bus)

	payload := json.RawMessage(`{"customer_id":"cust-1","amount":50}`)
	_, err := reg.Dispatch(context.Background(), "settleCustomerDue", payload)
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if !checkout.called {
		t.Fatal("expected checkout.SettleCustomerDue to be called via command bus")
	}
}

// Running a workflow through the function registry needs the permission the
// REST execute route checks; a user who may only build workflows must not be
// able to run them this way.
func TestAttachToRegistry_ExecuteWorkflowRequiresManage(t *testing.T) {
	reg := functions.NewRegistry()
	AttachToRegistry(reg, NewBus(nil))

	perm, ok := reg.GetPermission("executeWorkflow")
	if !ok {
		t.Fatal("executeWorkflow is not registered")
	}
	want := functions.Permission{Resource: "workflow", Action: plugincaps.ActionManage}
	if perm != want {
		t.Fatalf("executeWorkflow permission = %+v, want %+v", perm, want)
	}
}

// A company's rule before a void reads the sale it voids.
func TestAttachToRegistry_AVoidNamesItsSale(t *testing.T) {
	bus := NewBus(nil)
	WireBus(bus, WireDeps{Registry: testRegistryWithCheckout(&stubCheckoutPort{})})
	reg := functions.NewRegistry()
	AttachToRegistry(reg, bus)
	for name, want := range map[string]functions.RecordKey{
		"processVoidTransaction": {Entity: "Sale", IDKey: "sale_id"},
		"processSaleTransaction": {},
	} {
		if call, ok := reg.Describe(name); !ok || call.About != want {
			t.Errorf("%s is about %+v (%v), want %+v", name, call.About, ok, want)
		}
	}
}
