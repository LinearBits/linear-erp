package service

import (
	"context"
	"encoding/json"
	"testing"

	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_activateContract(t *testing.T) {
	mock, ctx := withStoredContract(t, map[string]any{
		"id": "k1", "tenant_id": "t1", "company_id": "c1",
		"contract_number": "B2B-001", "customer_id": "cust-1", "status": "draft",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.New(crud.NewCRUDPort(mock))))
	out, err := reg.Dispatch(ctx, "activateContract", json.RawMessage(`{"id":"k1"}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok || m["status"] != "active" || m["activated_at"] == nil {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.New(crud.NewCRUDPort(testutil.NewMockEntityRepository()))))
	spec := b2btypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

// withStoredContract registers a CRUD-backed B2bContract service seeded with one row.
func withStoredContract(t *testing.T, row map[string]any) (*testutil.MockEntityRepository, context.Context) {
	t.Helper()
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	mock := testutil.NewMockEntityRepository()
	mock.Seed(b2btypes.EntityB2bContract, row)
	crud.Register(b2btypes.EntityB2bContract, crud.NewCRUDService(
		crud.EntityConfig{EntityName: b2btypes.EntityB2bContract},
		crud.NewCRUDPort(mock), nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{},
	))
	return mock, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

func TestRegisterFunctions_terminateContract(t *testing.T) {
	mock, ctx := withStoredContract(t, map[string]any{
		"id": "k1", "tenant_id": "t1", "company_id": "c1",
		"contract_number": "B2B-9", "customer_id": "cust-1", "status": "active",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.New(crud.NewCRUDPort(mock))))
	raw, _ := json.Marshal(terminateContractPayload{ID: "k1", Reason: "Breach"})
	if _, err := reg.Dispatch(ctx, "terminateContract", raw); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	stored, err := mock.Get(ctx, b2btypes.EntityB2bContract, "k1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if stored["status"] != "terminated" || stored["termination_reason"] != "Breach" || stored["terminated_at"] == nil {
		t.Fatalf("termination not persisted: %#v", stored)
	}
}

func TestRegisterFunctions_terminateContractNeedsReason(t *testing.T) {
	mock, ctx := withStoredContract(t, map[string]any{
		"id": "k1", "tenant_id": "t1", "company_id": "c1",
		"contract_number": "B2B-9", "customer_id": "cust-1", "status": "active",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.New(crud.NewCRUDPort(mock))))
	if _, err := reg.Dispatch(ctx, "terminateContract", json.RawMessage(`{"id":"k1","reason":" "}`)); err == nil {
		t.Fatal("terminated without a reason")
	}
	if stored, _ := mock.Get(ctx, b2btypes.EntityB2bContract, "k1"); stored["status"] != "active" {
		t.Fatalf("stored = %#v", stored)
	}
}

func TestRegisterFunctions_activateContract_rejectsTerminated(t *testing.T) {
	_, ctx := withStoredContract(t, map[string]any{
		"id": "k2", "tenant_id": "t1", "company_id": "c1",
		"contract_number": "B2B-10", "customer_id": "cust-1", "status": "terminated",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.New(crud.NewCRUDPort(testutil.NewMockEntityRepository()))))
	if _, err := reg.Dispatch(ctx, "activateContract", json.RawMessage(`{"id":"k2"}`)); err == nil {
		t.Fatal("expected a terminated contract not to be activated")
	}
}
