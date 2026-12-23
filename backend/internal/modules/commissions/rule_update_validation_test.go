package commissions_test

import (
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/commissions"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestCommissionRuleUpdate_ValidatesStoredTypeAndRate(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CommissionRule",
		map[string]any{"id": "percent", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Percentage", "commission_type": "percentage", "rate_percent": 5.0, "status": "draft"},
		map[string]any{"id": "fixed", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Fixed", "commission_type": "fixed_amount", "rate_percent": 150.0, "status": "draft"},
	)
	module := commissions.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("CommissionRule")
	ctx := testutil.AdminContext(t)
	for _, tc := range []struct {
		id    string
		patch map[string]any
	}{
		{"percent", map[string]any{"rate_percent": 101}},
		{"fixed", map[string]any{"commission_type": "percentage"}},
	} {
		if _, err := svc.Update(ctx, tc.id, tc.patch); err == nil {
			t.Fatalf("accepted invalid commission rule patch: %#v", tc.patch)
		}
	}
	if _, err := svc.Update(ctx, "fixed", map[string]any{"rate_percent": 250}); err != nil {
		t.Fatalf("valid fixed amount update: %v", err)
	}
	stored, err := repo.Get(ctx, "CommissionRule", "fixed")
	if err != nil || stored["commission_type"] != "fixed_amount" || stored["rate_percent"] != 250.0 {
		t.Fatalf("stored rule = %#v, err = %v", stored, err)
	}
}

// A rule saved for a channel no sale is recorded in still loads and saves
// other changes; it cannot be moved to such a channel, or created with one.
func TestCommissionRuleChannelOnlyPOSOrAny(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CommissionRule",
		map[string]any{"id": "web", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Web", "commission_type": "percentage", "rate_percent": 5.0, "sales_channel": "online", "status": "active"},
	)
	module := commissions.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("CommissionRule")
	ctx := testutil.AdminContext(t)
	if _, err := svc.Update(ctx, "web", map[string]any{"name": "Old web rule", "status": "inactive"}); err != nil {
		t.Fatalf("editing a rule saved for another channel: %v", err)
	}
	for _, channel := range []string{"online", "sales_order"} {
		if _, err := svc.Update(ctx, "web", map[string]any{"sales_channel": channel}); err == nil {
			t.Fatalf("moved a rule to %q, which no sale is recorded in", channel)
		}
		if _, err := svc.Create(ctx, map[string]any{"name": "New", "rate_percent": 5, "sales_channel": channel}); err == nil {
			t.Fatalf("created a rule for %q", channel)
		}
	}
	if _, err := svc.Update(ctx, "web", map[string]any{"sales_channel": "POS"}); err != nil {
		t.Fatalf("moving the rule to POS: %v", err)
	}
	stored, err := repo.Get(ctx, "CommissionRule", "web")
	if err != nil || stored["name"] != "Old web rule" || stored["sales_channel"] != "pos" {
		t.Fatalf("stored rule = %#v, err = %v", stored, err)
	}
}

// A rule that covers invoices says when they earn; one for the till does not
// count them.
func TestCommissionRuleSaysWhenAnInvoiceEarns(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CommissionRule",
		map[string]any{"id": "both", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Both", "commission_type": "percentage", "rate_percent": 5.0, "status": "active"},
	)
	module := commissions.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc, ctx := crud.Get("CommissionRule"), testutil.AdminContext(t)
	for name, refused := range map[string]map[string]any{
		"an unknown moment":        {"earn_on": "shipped"},
		"invoices without one":     {"sales_channel": "invoice"},
		"the till with one":        {"sales_channel": "pos", "earn_on": "paid"},
		"invoices with it removed": {"sales_channel": "invoice", "earn_on": ""},
	} {
		if _, err := svc.Update(ctx, "both", refused); err == nil {
			t.Fatalf("accepted %s: %#v", name, refused)
		}
	}
	stored := func(patch map[string]any) map[string]any {
		t.Helper()
		if _, err := svc.Update(ctx, "both", patch); err != nil {
			t.Fatalf("%#v: %v", patch, err)
		}
		row, err := repo.Get(ctx, "CommissionRule", "both")
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	if row := stored(map[string]any{"earn_on": " Paid "}); row["earn_on"] != "paid" {
		t.Fatalf("stored rule = %#v", row)
	}
	if row := stored(map[string]any{"sales_channel": "invoice"}); row["earn_on"] != "paid" || row["sales_channel"] != "invoice" {
		t.Fatalf("stored rule = %#v", row)
	}
	if row := stored(map[string]any{"sales_channel": "pos"}); row["earn_on"] != nil {
		t.Fatalf("a till rule kept when invoices earn: %#v", row)
	}
}
