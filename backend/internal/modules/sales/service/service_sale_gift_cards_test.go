package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func giftCardSaleFixture(t *testing.T) (*testutil.MockEntityRepository, Service, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-gc", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Mug", "price": 20.0, "sku": "MUG", "allow_negative_stock": true,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-gc", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Main", "status": "active",
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			crudPort := crud.NewCRUDPort(repo)
			registerTestLookupPorts(r, crudPort)
			return r
		}(),
		EventBus: testutil.NewEventRecorder().Bus,
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	return repo, svc, ctx
}

func TestProcessSale_SellsGiftCardLine(t *testing.T) {
	repo, svc, ctx := giftCardSaleFixture(t)

	res, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-gc", Quantity: 1, UnitPrice: decimal.NewFromFloat(20)},
			// The POS open-value line: not a catalog product.
			{ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromFloat(50), IsGiftCard: true},
		},
		Subtotal:       decimal.NewFromFloat(70),
		Total:          decimal.NewFromFloat(70),
		PaymentMethod:  "cash",
		AmountReceived: decimal.NewFromFloat(70),
		WarehouseID:    "wh-gc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GiftCards) != 1 || res.GiftCards[0].Amount != 50 || res.GiftCards[0].CardNumber == "" {
		t.Fatalf("expected one 50.00 card in the response, got %+v", res.GiftCards)
	}
	products, _, _ := repo.List(ctx, "Product", map[string]any{"sku": systemGiftCardSKU}, 5, 0)
	if len(products) != 1 || products[0]["product_type"] != "gift_card" || conv.ToBool(products[0]["track_inventory"]) {
		t.Fatalf("system gift card product not provisioned as a non-stock gift card: %+v", products)
	}
	issues, _, _ := repo.List(ctx, "GiftCardTransaction", map[string]any{"transaction_type": "ISSUE"}, 10, 0)
	if len(issues) != 1 || conv.ToFloat64(issues[0]["amount"]) != 50 {
		t.Fatalf("expected one ISSUE of 50, got %+v", issues)
	}

	// A second gift card sale reuses the system product.
	if _, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items:          []types.ProcessSaleItem{{ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromFloat(25), IsGiftCard: true}},
		Subtotal:       decimal.NewFromFloat(25),
		Total:          decimal.NewFromFloat(25),
		PaymentMethod:  "cash",
		AmountReceived: decimal.NewFromFloat(25),
		WarehouseID:    "wh-gc",
	}); err != nil {
		t.Fatal(err)
	}
	products, _, _ = repo.List(ctx, "Product", map[string]any{"sku": systemGiftCardSKU}, 5, 0)
	if len(products) != 1 {
		t.Fatalf("system gift card product duplicated: %d rows", len(products))
	}
}

func TestProcessSale_GiftCardLineRules(t *testing.T) {
	cases := []struct {
		name string
		req  types.ProcessSaleRequest
	}{
		{"discount on gift card value", types.ProcessSaleRequest{
			SessionID:      testSessionID,
			IdempotencyKey: testSaleKey(),
			Items:          []types.ProcessSaleItem{{ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromFloat(50), IsGiftCard: true}},
			Subtotal:       decimal.NewFromFloat(50), Discount: decimal.NewFromFloat(5), Total: decimal.NewFromFloat(45),
			PaymentMethod: "cash", AmountReceived: decimal.NewFromFloat(45), WarehouseID: "wh-gc",
		}},
		{"zero amount", types.ProcessSaleRequest{
			SessionID:      testSessionID,
			IdempotencyKey: testSaleKey(),
			Items:          []types.ProcessSaleItem{{ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.Zero, IsGiftCard: true}},
			Subtotal:       decimal.Zero, Total: decimal.Zero, PaymentMethod: "cash", WarehouseID: "wh-gc",
		}},
		{"quantity above one", types.ProcessSaleRequest{
			SessionID:      testSessionID,
			IdempotencyKey: testSaleKey(),
			Items:          []types.ProcessSaleItem{{ProductID: "gift_card", Quantity: 2, UnitPrice: decimal.NewFromFloat(10), IsGiftCard: true}},
			Subtotal:       decimal.NewFromFloat(20), Total: decimal.NewFromFloat(20),
			PaymentMethod: "cash", AmountReceived: decimal.NewFromFloat(20), WarehouseID: "wh-gc",
		}},
		// Only is_gift_card makes a gift card line; "gift_card" is no product.
		{"gift card product id without is_gift_card", types.ProcessSaleRequest{
			SessionID:      testSessionID,
			IdempotencyKey: testSaleKey(),
			Items:          []types.ProcessSaleItem{{ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromFloat(20)}},
			Subtotal:       decimal.NewFromFloat(20), Total: decimal.NewFromFloat(20),
			PaymentMethod: "cash", AmountReceived: decimal.NewFromFloat(20), WarehouseID: "wh-gc",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, svc, ctx := giftCardSaleFixture(t)
			if _, err := svc.ProcessSaleTransaction(ctx, tc.req); err == nil {
				t.Fatal("expected the sale to be refused")
			}
			if issues, _, _ := repo.List(ctx, "GiftCardTransaction", map[string]any{}, 10, 0); len(issues) != 0 {
				t.Fatalf("a refused sale issued card value: %+v", issues)
			}
		})
	}
}

func TestIsGiftCardSaleItem(t *testing.T) {
	if isGiftCardSaleItem(types.ProcessSaleItem{ProductID: "gift_card"}) ||
		!isGiftCardSaleItem(types.ProcessSaleItem{ProductID: "p1", IsGiftCard: true}) ||
		isGiftCardSaleItem(types.ProcessSaleItem{ProductID: "p1"}) {
		t.Fatal("gift card line detection mismatch")
	}
}

// A replayed completed sale lists its cards again without the PIN (shown once)
// and flags them so the POS offers a PIN reset.
func TestProcessSale_GiftCardReplayWithholdsPIN(t *testing.T) {
	_, svc, ctx := giftCardSaleFixture(t)
	req := types.ProcessSaleRequest{
		SessionID:      testSessionID,
		Items:          []types.ProcessSaleItem{{ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromFloat(40), IsGiftCard: true}},
		Subtotal:       decimal.NewFromFloat(40),
		Total:          decimal.NewFromFloat(40),
		PaymentMethod:  "cash",
		AmountReceived: decimal.NewFromFloat(40),
		WarehouseID:    "wh-gc",
		IdempotencyKey: "gc-replay-1",
	}
	first, err := svc.ProcessSaleTransaction(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.GiftCards) != 1 || first.GiftCards[0].PINWithheld {
		t.Fatalf("first response: %+v", first.GiftCards)
	}
	again, err := svc.ProcessSaleTransaction(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.GiftCards) != 1 {
		t.Fatalf("replay lost the issued card: %+v", again.GiftCards)
	}
	got := again.GiftCards[0]
	if got.PIN != "" || !got.PINWithheld || got.CardNumber != first.GiftCards[0].CardNumber || got.Amount != 40 {
		t.Fatalf("replayed card mismatch: %+v (first %+v)", got, first.GiftCards[0])
	}
}
