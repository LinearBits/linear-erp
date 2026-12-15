package service

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestProcessSaleTransaction_MissingTenantID(t *testing.T) {
	ctx := context.Background() // no tenant scope
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSalesRepo{}),
			Registry: func() pluginkit.ServiceRegistry {
				r := salesTestRegistry(crud.NewCRUDPort(&stubSalesRepo{}))
				return r
			}(),
			EventBus: events.NewBus(),
			Audit:    nil,
			TxMgr:    &stubTxManager{},
			Redis:    nil,
			Outbox:   nil,
		}),
		nopSaleStore{},
	)
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items:          []types.ProcessSaleItem{},
	})
	if err == nil {
		t.Fatal("expected error for missing tenant_id")
	}
}

// BWC-514: sale mutations reject cross-tenant scope overrides fail-closed.
func TestProcessSaleTransaction_RejectsCrossTenantScope_BWC514(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-a", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSalesRepo{}),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(&stubSalesRepo{}))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    &stubTxManager{},
	}), nopSaleStore{})
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		TenantID:       "tenant-b",
		CompanyID:      "c1",
		Items:          []types.ProcessSaleItem{{ProductID: "p1", Quantity: 1, UnitPrice: decimal.NewFromInt(10)}},
		Total:          decimal.NewFromInt(10),
		PaymentMethod:  "cash",
	})
	if err == nil {
		t.Fatal("expected cross-tenant sale request to be rejected")
	}
}

func TestProcessSaleTransaction_EmptyItems(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSalesRepo{}),
			Registry: func() pluginkit.ServiceRegistry {
				r := salesTestRegistry(crud.NewCRUDPort(&stubSalesRepo{}))
				return r
			}(),
			EventBus: events.NewBus(),
			Audit:    nil,
			TxMgr:    &stubTxManager{},
			Redis:    nil,
			Outbox:   nil,
		}),
		nopSaleStore{},
	)
	_, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items:          []types.ProcessSaleItem{},
		Total:          decimal.NewFromFloat(100.0),
		PaymentMethod:  "cash",
	})
	if err == nil {
		t.Fatal("expected error for empty or invalid line items")
	}
	if !strings.Contains(err.Error(), "at least one valid item") {
		t.Fatalf("expected valid item error, got: %v", err)
	}
}

// --- Tests: VoidSale ---

type stubSalesRepoWithSale struct {
	stubSalesRepo
	sale map[string]any
}

func (r *stubSalesRepoWithSale) Get(_ context.Context, _, id string) (map[string]any, error) {
	if r.sale != nil && r.sale["id"] == id {
		return r.sale, nil
	}
	return nil, apperr.NotFound("sale", id)
}

func TestVoidSale_AlreadyVoided(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	repo := &stubSalesRepoWithSale{
		sale: map[string]any{"id": "sale-1", "status": "voided", "tenant_id": "t1", "company_id": "c1"},
	}
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
			Registry: func() pluginkit.ServiceRegistry {
				r := salesTestRegistry(crud.NewCRUDPort(repo))
				return r
			}(),
			EventBus: events.NewBus(),
			Audit:    nil,
			TxMgr:    &stubTxManager{},
			Redis:    nil,
			Outbox:   nil,
		}),
		nopSaleStore{},
	)
	_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "sale-1", Reason: "duplicate"})
	if err == nil {
		t.Fatal("expected error for already-voided sale")
	}
}

func TestVoidSale_NotFound(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSalesRepo{}),
			Registry: func() pluginkit.ServiceRegistry {
				r := salesTestRegistry(crud.NewCRUDPort(&stubSalesRepo{}))
				return r
			}(),
			EventBus: events.NewBus(),
			Audit:    nil,
			TxMgr:    &stubTxManager{},
			Redis:    nil,
			Outbox:   nil,
		}),
		nopSaleStore{},
	)
	_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "nonexistent", Reason: "test"})
	if err == nil {
		t.Fatal("expected error for nonexistent sale")
	}
}

func TestProcessSaleItems_RequiresProductCache(t *testing.T) {
	svc := &DefaultService{}
	err := svc.processSaleItems(context.Background(), crud.NewCRUDPort(&stubSalesRepo{}), saleParams{
		Items: []types.ProcessSaleItem{{ProductID: "p1", Quantity: 1}},
	})
	if err == nil {
		t.Fatal("expected error when product cache is not configured")
	}
	if !strings.Contains(err.Error(), "product cache missing") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Tests: SettleCustomerDue ---

func TestSettleCustomerDue_MissingCustomerID(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSalesRepo{}),
			Registry: func() pluginkit.ServiceRegistry {
				r := salesTestRegistry(crud.NewCRUDPort(&stubSalesRepo{}))
				return r
			}(),
			EventBus: events.NewBus(),
			Audit:    nil,
			TxMgr:    &stubTxManager{},
			Redis:    nil,
			Outbox:   nil,
		}),
		nopSaleStore{},
	)
	_, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{IdempotencyKey: "settle-key-1", Amount: decimal.NewFromFloat(100.0)})
	if err == nil {
		t.Fatal("expected error for missing customer_id")
	}
}

func TestSettleCustomerDue_NegativeAmount(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	svc := newServiceWith(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSalesRepo{}),
			Registry: func() pluginkit.ServiceRegistry {
				r := salesTestRegistry(crud.NewCRUDPort(&stubSalesRepo{}))
				return r
			}(),
			EventBus: events.NewBus(),
			Audit:    nil,
			TxMgr:    &stubTxManager{},
			Redis:    nil,
			Outbox:   nil,
		}),
		nopSaleStore{},
	)
	_, err := svc.SettleCustomerDue(ctx, types.SettleCustomerDueRequest{
		IdempotencyKey: "settle-key-2",
		CustomerID:     "c1",
		Amount:         decimal.NewFromFloat(-50.0),
	})
	if err == nil {
		t.Fatal("expected error for non-positive amount")
	}
}

func TestDefaultService_ResolvePrice(t *testing.T) {
	isolatePricingTestGlobals(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "t1", "c1")

	// Seed product
	repo.Seed("Product", map[string]any{
		"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1",
	})

	// Seed price list
	repo.Seed("PriceList", map[string]any{
		"id": "pl1", "name": "Wholesale", "status": "active", "tenant_id": "t1", "company_id": "c1",
		"items": []any{map[string]any{"product_id": "p1", "price": 80.0}},
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 1})
	if err != nil {
		t.Fatalf("ResolvePrice: %v", err)
	}
	if out.FinalPrice.InexactFloat64() != 80.0 {
		t.Errorf("expected price 80 from price list; got %v", out.FinalPrice)
	}
}

func TestDefaultService_ResolveBulkPrices(t *testing.T) {
	isolatePricingTestGlobals(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "t1", "c1")
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0})
	repo.Seed("Product", map[string]any{"id": "p2", "price": 200.0})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ResolveBulkPrices(ctx, types.ResolveBulkPricesRequest{
		Items: []types.ResolvePriceRequest{
			{ProductID: "p1", Quantity: 1},
			{ProductID: "p2", Quantity: 2},
		},
	})
	if err != nil {
		t.Fatalf("ResolveBulkPrices: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("expected 2 items; got %d", len(out.Items))
	}
	if out.Items[0].FinalPrice.InexactFloat64() != 100.0 || out.Items[1].FinalPrice.InexactFloat64() != 200.0 {
		t.Errorf("unexpected prices: %v, %v", out.Items[0].FinalPrice, out.Items[1].FinalPrice)
	}
}

func TestDefaultService_ApplyPromotions(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "t1", "c1")

	// Seed promotion: 10% off
	repo.Seed("Promotion", map[string]any{
		"id": "promo1", "name": "10% Off", "status": "active", "tenant_id": "t1", "company_id": "c1",
		"applies_to": "all", "promotion_type": "percentage", "discount_value": 10.0,
	})
	// Promotions are computed from catalog prices, not the request's unit_price.
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "P1", "price": 100.0})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ApplyPromotions(ctx, types.ApplyPromotionsRequest{
		Items: []types.LineItemDTO{
			{ProductID: "p1", Quantity: 1, UnitPrice: decimal.NewFromFloat(100.0)},
		},
	})
	if err != nil {
		t.Fatalf("ApplyPromotions: %v", err)
	}
	if out.TotalDiscount.InexactFloat64() != 10.0 {
		t.Errorf("expected discount 10; got %v", out.TotalDiscount)
	}
}
