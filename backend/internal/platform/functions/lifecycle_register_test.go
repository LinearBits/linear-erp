package functions

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type lifecycleRepository struct {
	plugincaps.CRUDPort
	updateErr error
	entity    string
	id        string
	payload   map[string]any
}

func (r *lifecycleRepository) Get(_ context.Context, _ string, id string) (map[string]any, error) {
	return map[string]any{"id": id, "status": "draft"}, nil
}

func (r *lifecycleRepository) Update(_ context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	r.entity = entity
	r.id = id
	r.payload = payload
	if r.updateErr != nil {
		return nil, r.updateErr
	}
	result := make(map[string]any, len(payload)+1)
	for key, value := range payload {
		result[key] = value
	}
	result["persisted"] = true
	return result, nil
}

func TestRegisterMapLifecyclePersistsThroughCRUD(t *testing.T) {
	repo := registerLifecycleRepository(t, "FixedAsset")
	registry := NewRegistry()
	RegisterMapLifecycle(registry, "acquireAsset", "fixedAsset", "fixedasset", "edit",
		func(_ context.Context, data map[string]any) error {
			data["status"] = "active"
			return nil
		})

	result, err := registry.Dispatch(context.Background(), "acquireAsset", json.RawMessage(`{"id":"asset-1"}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if repo.entity != "FixedAsset" || repo.id != "asset-1" || repo.payload["status"] != "active" {
		t.Fatalf("repository update = entity %q id %q payload %#v", repo.entity, repo.id, repo.payload)
	}
	row, ok := result.(map[string]any)
	if !ok || row["persisted"] != true {
		t.Fatalf("result = %#v", result)
	}
}

func TestRegisterMapLifecyclePropagatesRepositoryError(t *testing.T) {
	repo := registerLifecycleRepository(t, "Timesheet")
	wantErr := errors.New("repository write failed")
	repo.updateErr = wantErr
	registry := NewRegistry()
	RegisterMapLifecycle(registry, "submitTimesheet", "timesheet", "timesheet", "edit",
		func(_ context.Context, data map[string]any) error {
			data["status"] = "submitted"
			return nil
		})

	_, err := registry.Dispatch(context.Background(), "submitTimesheet", json.RawMessage(`{"id":"expense-1"}`))
	if !errors.Is(err, wantErr) {
		t.Fatalf("Dispatch error = %v, want %v", err, wantErr)
	}
	if repo.entity != "Timesheet" || repo.id != "expense-1" || repo.payload["status"] != "submitted" {
		t.Fatalf("repository update = entity %q id %q payload %#v", repo.entity, repo.id, repo.payload)
	}
}

func TestRegisterMapLifecycleFailsBeforeMutationWhenCRUDUnavailable(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	called := false
	registry := NewRegistry()
	RegisterMapLifecycle(registry, "submitTimesheet", "timesheet", "timesheet", "edit",
		func(_ context.Context, data map[string]any) error {
			called = true
			data["status"] = "submitted"
			return nil
		})

	_, err := registry.Dispatch(context.Background(), "submitTimesheet", json.RawMessage(`{"id":"expense-1"}`))
	if err == nil {
		t.Fatal("expected unavailable persistence error")
	}
	if called {
		t.Fatal("lifecycle mutation ran without CRUD persistence")
	}
}

func TestRegisterMapLifecycleTakesOnlyTheID(t *testing.T) {
	repo := registerLifecycleRepository(t, "Timesheet")
	registry := NewRegistry()
	RegisterMapLifecycle(registry, "submitTimesheet", "timesheet", "timesheet", "edit",
		func(_ context.Context, data map[string]any) error {
			data["status"] = "submitted"
			return nil
		})

	for _, payload := range []string{
		`{"timesheet":{"id":"ts-1"}}`,
		`{"id":"ts-1","status":"approved"}`,
		`{}`,
	} {
		if _, err := registry.Dispatch(context.Background(), "submitTimesheet", json.RawMessage(payload)); err == nil {
			t.Errorf("Dispatch(%s) succeeded", payload)
		}
	}
	if repo.payload != nil {
		t.Fatalf("persisted %#v", repo.payload)
	}
}

func registerLifecycleRepository(t *testing.T, entityName string) *lifecycleRepository {
	t.Helper()
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := &lifecycleRepository{}
	service := crud.NewCRUDService(crud.EntityConfig{EntityName: entityName}, repo, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	crud.Register(entityName, service)
	return repo
}

func TestLifecycleVerbDropsTheEntityWords(t *testing.T) {
	cases := []struct{ function, entity, want string }{
		{"approveBudgetLine", "BudgetLine", "approve"},
		{"closeBudget", "Budget", "close"},
		{"redeemTicket", "IssuedTicket", "redeem"},
		{"redeemReward", "LoyaltyReward", "redeem"},
		{"pauseSubscription", "CustomerSubscription", "pause"},
		{"activateContract", "B2bContract", "activate"},
		{"activateMembership", "Member", "activate"},
		{"markNoShow", "Appointment", "mark_no_show"},
		{"confirmBooking", "Appointment", "confirm_booking"},
		{"markReservationNoShow", "Reservation", "mark_no_show"},
		{"postJournal", "JournalEntry", "post"},
		{"shipStockTransfer", "StockTransfer", "ship"},
		{"submit_rma_request", "RmaRequest", "submit"},
		{"budget", "Budget", "budget"},
	}
	for _, tc := range cases {
		if got := LifecycleVerb(tc.function, tc.entity); got != tc.want {
			t.Errorf("LifecycleVerb(%s, %s) = %q, want %q", tc.function, tc.entity, got, tc.want)
		}
	}
}

func TestLifecycleFunctionsDescribeEveryRegistration(t *testing.T) {
	r := NewRegistry()
	RegisterMapLifecycle(r, "approveBudgetLine", "budgetLine", "budgetline", plugincaps.ActionApprove,
		func(context.Context, map[string]any) error { return nil })
	RegisterTyped(r, "rejectTimesheet", func(context.Context, LifecycleRequest) (map[string]any, error) { return nil, nil },
		WithPermission("timesheet", plugincaps.ActionApprove),
		WithLifecycle(Lifecycle{Entity: "timesheet", ReasonKey: "reason", ReasonRequired: true}))
	RegisterTyped(r, "approvePurchaseOrder", func(context.Context, LifecycleRequest) (map[string]any, error) { return nil, nil },
		WithPermission("purchaseorder", plugincaps.ActionView),
		WithLifecycle(Lifecycle{Entity: "purchase_order", IDKey: "purchase_order_id", ReasonKey: "comments",
			ActionKey: "action", Actions: []string{"submit", "Approve", "approve", "reject"}}))
	RegisterTyped(r, "submitExpenseForApproval", func(context.Context, LifecycleRequest) (map[string]any, error) { return nil, nil },
		WithPermission("expense", plugincaps.ActionEdit),
		WithLifecycle(Lifecycle{Entity: "expense", Verb: "submit", IDKey: "expense_id"}))
	RegisterTyped(r, "getExpense", func(context.Context, LifecycleRequest) (map[string]any, error) { return nil, nil },
		WithPermission("expense", plugincaps.ActionView), WithReadOnly())

	want := []LifecycleFunction{
		{Name: "approveBudgetLine", Entity: "BudgetLine", Verb: "approve", IDKey: "id"},
		{Name: "approvePurchaseOrder", Entity: "PurchaseOrder", IDKey: "purchase_order_id", ReasonKey: "comments",
			ActionKey: "action", Actions: []string{"approve", "reject", "submit"}},
		{Name: "rejectTimesheet", Entity: "Timesheet", Verb: "reject", IDKey: "id", ReasonKey: "reason", ReasonRequired: true},
		{Name: "submitExpenseForApproval", Entity: "Expense", Verb: "submit", IDKey: "expense_id"},
	}
	got := r.LifecycleFunctions()
	if len(got) != len(want) {
		t.Fatalf("LifecycleFunctions() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].Entity != want[i].Entity || got[i].Verb != want[i].Verb ||
			got[i].IDKey != want[i].IDKey || got[i].ReasonKey != want[i].ReasonKey || got[i].ReasonRequired != want[i].ReasonRequired ||
			got[i].ActionKey != want[i].ActionKey || !slicesEqual(got[i].Actions, want[i].Actions) {
			t.Errorf("LifecycleFunctions()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if entities := r.LifecycleEntities(); entities["rejectTimesheet"] != "Timesheet" || len(entities) != 4 {
		t.Errorf("LifecycleEntities() = %v", entities)
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
