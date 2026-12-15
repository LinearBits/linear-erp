package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// publishedCheckoutRule answers pos.checkout.validate from a published company
// revision and leaves every other key to the built-in behaviour.
type publishedCheckoutRule struct{}

func (publishedCheckoutRule) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != "pos.checkout.validate" {
		return nil, nil
	}
	return &runner.Result{
		Output: map[string]any{"valid": true},
		Trace:  map[string]any{"source": "company", "revision": 2},
	}, nil
}

func (publishedCheckoutRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (publishedCheckoutRule) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The sale stores which published rule decided it, inside its raw_payload.
func TestProcessSaleTransaction_StoresPublishedRulesThatDecided(t *testing.T) {
	runner.Register(publishedCheckoutRule{})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Widget", "price": 10.0, "sku": "W1", "allow_negative_stock": true,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Main", "status": "active",
	})
	rec := testutil.NewEventRecorder()
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: salesTestRegistry(crud.NewCRUDPort(repo)),
		EventBus: rec.Bus, TxMgr: testutil.NoOpTxManager{},
	}), newMockSaleStore(repo))
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})

	res, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items:          []types.ProcessSaleItem{{ProductID: "prod-1", Quantity: 2, UnitPrice: decimal.NewFromFloat(10)}},
		Subtotal:       decimal.NewFromFloat(20),
		Total:          decimal.NewFromFloat(20),
		PaymentMethod:  "cash",
		WarehouseID:    "wh-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := repo.Get(ctx, "Sale", res.SaleID)
	if err != nil {
		t.Fatal(err)
	}
	got := logicinvoke.DecisionsFromPayload(stored)
	want := logicinvoke.Decision{Key: "pos.checkout.validate", Source: "company", Revision: 2, Outcome: "valid"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("stored decisions = %+v, want [%+v]", got, want)
	}
}
