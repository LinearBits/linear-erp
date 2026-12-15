package service

import (
	"context"
	"math"
	"net/http"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// sliceOutbox records Enqueue calls (no DB); implements [events.OutboxWriter].
type sliceOutbox struct {
	mu  sync.Mutex
	evs []events.Event
}

func (o *sliceOutbox) Enqueue(_ context.Context, e events.Event) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.evs = append(o.evs, e)
	return nil
}

func (o *sliceOutbox) snapshot() []events.Event {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]events.Event(nil), o.evs...)
}

// Ensures ProcessSaleTransaction publishes SaleCreated on success path wiring (integration-light).
func TestProcessSaleTransaction_PublishesSaleCreated(t *testing.T) {
	rec := testutil.NewEventRecorder()
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Widget", "price": 10.0, "sku": "W1", "allow_negative_stock": true,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl1", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-1", "warehouse_id": "wh-1",
		"quantity_on_hand": 100.0, "quantity_available": 100.0,
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}(), EventBus: rec.Bus, TxMgr: testutil.NoOpTxManager{}}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-1", Quantity: 2.0, UnitPrice: decimal.NewFromFloat(10.0)},
		},
		Subtotal:      decimal.NewFromFloat(20.0),
		Total:         decimal.NewFromFloat(20.0),
		PaymentMethod: "cash",
		WarehouseID:   "wh-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	evs := rec.Events()
	var saw bool
	for _, e := range evs {
		if e.Type == events.SaleCreated {
			saw = true
			break
		}
	}
	if !saw {
		t.Fatalf("expected SaleCreated in %+v", evs)
	}
}

// With a transactional outbox configured, SaleCreated must be enqueued for post-commit delivery
// (immediate bus publish skipped so the poller does not duplicate).
func TestProcessSaleTransaction_EnqueuesSaleCreatedWhenOutboxConfigured(t *testing.T) {
	rec := testutil.NewEventRecorder()
	ob := &sliceOutbox{}
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-2", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Gizmo", "price": 5.0, "sku": "G1", "allow_negative_stock": true,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-2", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl2", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-2", "warehouse_id": "wh-2",
		"quantity_on_hand": 50.0, "quantity_available": 50.0,
	})
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(repo))
			return r
		}(), EventBus: rec.Bus, TxMgr: testutil.NoOpTxManager{}, Outbox: ob}),
		newMockSaleStore(repo),
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-2", Quantity: 3.0, UnitPrice: decimal.NewFromFloat(5.0)},
		},
		Subtotal:      decimal.NewFromFloat(15.0),
		Total:         decimal.NewFromFloat(15.0),
		PaymentMethod: "card",
		WarehouseID:   "wh-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	queued := ob.snapshot()
	if len(queued) != 1 {
		t.Fatalf("expected 1 outbox event, got %d %+v", len(queued), queued)
	}
	if queued[0].Type != events.SaleCreated || queued[0].EntityID == "" || queued[0].TenantID == "" {
		t.Fatalf("unexpected outbox payload: %+v", queued[0])
	}
	if pm, ok := queued[0].Payload["payment_method"].(string); !ok || pm != "card" {
		t.Fatalf("expected payment_method in payload: %+v", queued[0].Payload)
	}
	for _, e := range rec.Events() {
		if e.Type == events.SaleCreated {
			t.Fatalf("unexpected synchronous SaleCreated on bus when using outbox: %+v", e)
		}
	}
}

// Stock movements must use the same reconciled unit price as the sale line (variant / tier pricing),
// not the parent product's base price.
func TestProcessSaleTransaction_StockMovementUsesReconciledVariantUnitPrice(t *testing.T) {
	ev := testutil.NewEventRecorder()
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-vp", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Item", "price": 10.0, "sku": "I1", "allow_negative_stock": true,
	})
	repo.Seed("ProductVariant", map[string]any{
		"id": "var-vp", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-vp", "price": 38.0, "pricing_mode": "fixed", "sku": "V1",
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-vp", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-vp", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-vp", "warehouse_id": "wh-vp",
		"quantity_on_hand": 100.0, "quantity_available": 100.0,
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}(), EventBus: ev.Bus, TxMgr: testutil.NoOpTxManager{}}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{
				ProductID:       "prod-vp",
				VariantID:       "var-vp",
				Quantity:        1,
				UnitPrice:       decimal.NewFromFloat(38.0),
				LineTotal:       decimal.NewFromFloat(38),
				PackageType:     "unit",
				UnitsPerPackage: 1,
			},
		},
		Subtotal:      decimal.NewFromFloat(38),
		Total:         decimal.NewFromFloat(38),
		PaymentMethod: "cash",
		WarehouseID:   "wh-vp",
	})
	if err != nil {
		t.Fatal(err)
	}
	levels, _, err := repo.List(ctx, "StockLevel", map[string]any{"id": "sl-vp"}, 1, 0)
	if err != nil || len(levels) == 0 {
		t.Fatalf("could not read stock level: %v", err)
	}
	if got := levels[0]["quantity_on_hand"].(float64); got != 99.0 {
		t.Fatalf("quantity_on_hand = %v, want 99 after single-unit sale", got)
	}
}

func TestProcessSaleTransaction_AppliesTenderBalanceEffects(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-ledger", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Ledger Item", "price": 18.0, "sku": "LEDGER", "allow_negative_stock": true,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-ledger", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-ledger", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-ledger", "warehouse_id": "wh-ledger",
		"quantity_on_hand": 100.0, "quantity_available": 100.0,
	})
	repo.Seed("GiftCard", map[string]any{
		"id": "gc-ledger", "tenant_id": "tenant-test", "company_id": "company-test",
		"code": "GC-LEDGER", "current_balance": 40.0, "status": "active",
	})
	repo.Seed("LoyaltyProgram", map[string]any{
		"id": "lp-ledger", "tenant_id": "tenant-test", "company_id": "company-test", "status": "active", "redemption_rate": 0.01,
	})
	repo.Seed("LoyaltyAccount", map[string]any{
		"id": "loyalty-ledger", "tenant_id": "tenant-test", "company_id": "company-test",
		"customer_id": "cust-ledger", "total_points": 100.0, "total_earned": 100.0,
	})
	repo.Seed("Customer", map[string]any{
		"id": "cust-ledger", "tenant_id": "tenant-test", "company_id": "company-test",
		"credit_limit": 10000.0, "account_balance": 2.0, "store_credit_balance": 3.0, "allow_credit": true,
	})
	// The 2 already owed is an open invoice.
	repo.Seed("Invoice", map[string]any{
		"id": "inv-owed", "tenant_id": "tenant-test", "company_id": "company-test", "customer_id": "cust-ledger",
		"invoice_type": "sales", "status": "sent", "balance_due": 2.0,
	})

	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
			Registry: func() pluginkit.ServiceRegistry {
				r := pluginkit.NewServiceRegistry()
				crudPort := crud.NewCRUDPort(repo)
				registerTestLookupPorts(r, crudPort)
				return r
			}(),
			EventBus: testutil.NewEventRecorder().Bus,
			TxMgr:    testutil.NoOpTxManager{},
		}),
		newMockSaleStore(repo),
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		CustomerID:     "cust-ledger",
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-ledger", Quantity: 1, UnitPrice: decimal.NewFromFloat(18.0)},
		},
		Subtotal:        decimal.NewFromFloat(18),
		Total:           decimal.NewFromFloat(18),
		PaymentMethod:   "split",
		AmountToAccount: decimal.NewFromFloat(5),
		SplitPayments: []byte(
			`[{"method":"cash","amount":10},{"method":"account_credit","amount":5},{"method":"store_credit","amount":3}]`,
		),
		GiftCards:       []byte(`[{"card_id":"gc-ledger","amount":4}]`),
		LoyaltyRedeemed: decimal.NewFromFloat(20),
		WarehouseID:     "wh-ledger",
	})
	if err != nil {
		t.Fatal(err)
	}

	payments, _, err := repo.List(ctx, "Payment", map[string]any{"reference_type": "sale"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Tenders are resolved server-side: gift card (4) and loyalty (20 pts × 0.01)
	// settle part of the 18 due, so the 10 cash split is recorded net of 4.20 change.
	wantPayments := map[string]float64{"cash": 5.8, "account_credit": 5, "store_credit": 3, "gift_card": 4, "loyalty_points": 0.2}
	if len(payments) != len(wantPayments) {
		t.Fatalf("expected %d materialized tender rows, got %d: %+v", len(wantPayments), len(payments), payments)
	}
	for _, pay := range payments {
		method, _ := pay["payment_method"].(string)
		want, ok := wantPayments[method]
		if got, _ := pay["amount"].(float64); !ok || math.Abs(got-want) > 0.001 {
			t.Fatalf("payment %s = %v, want %v", method, pay["amount"], want)
		}
	}

	cards, _, err := repo.List(ctx, "GiftCard", map[string]any{"id": "gc-ledger"}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := cards[0]["current_balance"]; got != 36.0 {
		t.Fatalf("gift card balance = %v, want 36", got)
	}
	giftCardTxs, _, err := repo.List(ctx, "GiftCardTransaction", map[string]any{"gift_card_id": "gc-ledger"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(giftCardTxs) != 1 || giftCardTxs[0]["amount"] != -4.0 {
		t.Fatalf("unexpected gift card transactions: %+v", giftCardTxs)
	}

	loyalties, _, err := repo.List(ctx, "LoyaltyAccount", map[string]any{"customer_id": "cust-ledger"}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := loyalties[0]["total_points"]; got != 80.0 {
		t.Fatalf("loyalty balance = %v, want 80 (100 redeemed 20; earn is subscriber-owned)", got)
	}
	loyaltyTxs, _, err := repo.List(ctx, "LoyaltyLedger", map[string]any{"customer_id": "cust-ledger"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(loyaltyTxs) != 1 {
		t.Fatalf("expected redeem loyalty transaction only (earn is subscriber-owned), got %+v", loyaltyTxs)
	}

	customerTxs, _, err := repo.List(ctx, "CustomerTransaction", map[string]any{"customer_id": "cust-ledger"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(customerTxs) != 2 {
		t.Fatalf("expected account charge and store credit transaction, got %+v", customerTxs)
	}
	// The account tender raises the receivable; the store_credit tender spends
	// store credit only — it neither pays down nor draws on the receivable.
	customers, _, err := repo.List(ctx, "Customer", map[string]any{"id": "cust-ledger"}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.ToFloat64(customers[0]["account_balance"]); math.Abs(got-7) > 0.001 {
		t.Fatalf("receivable = %v, want 2 + 5 charged = 7", got)
	}
	if got := conv.ToFloat64(customers[0]["store_credit_balance"]); math.Abs(got) > 0.001 {
		t.Fatalf("store credit = %v, want 3 - 3 spent = 0", got)
	}
}

// Regression: unknown product must surface as 422, not be wrapped into a 500 by ProcessSaleTransaction.
func TestProcessSaleTransaction_UnknownProductUnprocessableEntity(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-x", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
			Registry: func() pluginkit.ServiceRegistry {
				r := salesTestRegistry(crud.NewCRUDPort(repo))
				return r
			}(),
			EventBus: testutil.NewEventRecorder().Bus,
			TxMgr:    testutil.NoOpTxManager{},
		}),
		newMockSaleStore(repo),
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{ProductID: "no-such-product-uuid", Quantity: 1, UnitPrice: decimal.NewFromFloat(10)},
		},
		Subtotal:      decimal.NewFromFloat(10),
		Total:         decimal.NewFromFloat(10),
		PaymentMethod: "cash",
		WarehouseID:   "wh-x",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("HTTPStatus = %d, want %d; err=%v", apperr.HTTPStatus(err), http.StatusUnprocessableEntity, err)
	}
}
