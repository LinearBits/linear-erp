package subscriptions_test

import (
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/subscriptions"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// The form picks a customer and a plan; the list, the overview and the
// renewal invoice read their names, so the save fills them in.
func TestSubscriptionTakesTheNamesOfItsCustomerAndPlan(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	scope := map[string]any{"tenant_id": "tenant-test", "company_id": "company-test"}
	seed := func(entity, id string, fields map[string]any) {
		row := map[string]any{"id": id}
		for k, v := range scope {
			row[k] = v
		}
		for k, v := range fields {
			row[k] = v
		}
		repo.Seed(entity, row)
	}
	seed("Customer", "cust-1", map[string]any{"full_name": "Ada Lovelace"})
	seed("Customer", "cust-2", map[string]any{"full_name": "Grace Hopper"})
	seed("SubscriptionPlan", "plan-1", map[string]any{"name": "Gold"})
	seed("SubscriptionPlan", "plan-2", map[string]any{"name": "Silver"})
	module := subscriptions.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("CustomerSubscription")
	ctx := testutil.AdminContext(t)

	created, err := svc.Create(ctx, map[string]any{
		"customer_id": "cust-1", "plan_id": "plan-1", "amount": 10, "billing_cycle": "monthly",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created["customer_name"] != "Ada Lovelace" || created["plan_name"] != "Gold" {
		t.Fatalf("created = %v, want the customer's and the plan's names", created)
	}
	id := created["id"].(string)

	// An edit form sends every field back: a changed pick takes the new name.
	updated, err := svc.Update(ctx, id, map[string]any{
		"customer_id": "cust-2", "customer_name": "Ada Lovelace", "plan_id": "plan-2", "plan_name": "Gold",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated["customer_name"] != "Grace Hopper" || updated["plan_name"] != "Silver" {
		t.Fatalf("updated = %v, want the new customer's and plan's names", updated)
	}

	// A name typed on the form is kept.
	typed, err := svc.Update(ctx, id, map[string]any{"plan_id": "plan-1", "plan_name": "Gold (founders)"})
	if err != nil {
		t.Fatal(err)
	}
	if typed["plan_name"] != "Gold (founders)" {
		t.Fatalf("typed = %v, want the typed plan name", typed)
	}
	kept, err := svc.Update(ctx, id, map[string]any{"plan_id": "plan-1", "description": "renews yearly"})
	if err != nil {
		t.Fatal(err)
	}
	if kept["plan_name"] != "Gold (founders)" {
		t.Fatalf("kept = %v, an unchanged plan keeps its name", kept)
	}
}
