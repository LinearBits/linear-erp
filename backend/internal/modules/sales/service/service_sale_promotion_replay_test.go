package service

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestClaimAppliedPromotions_IdempotentOnReplay verifies ERP-A-02: replaying promotion
// claims for the same sale does not increment current_uses again.
func TestClaimAppliedPromotions_IdempotentOnReplay(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Promotion", map[string]any{
		"id": "promo-replay", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Replay Promo", "status": "active", "max_uses": 10.0, "current_uses": 0.0,
	})

	repo := &lockingPromoRepo{MockEntityRepository: mock, stockMu: &sync.Mutex{}, promoMu: &sync.Mutex{}}
	svc, ok := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(repo))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    lockingTxManager{},
	}), newMockSaleStore(repo.MockEntityRepository)).(*DefaultService)
	if !ok {
		t.Fatal("NewService did not return *DefaultService")
	}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})

	AppliedPromos, err := json.Marshal([]map[string]any{
		{"promotion_id": "promo-replay", "promotion_name": "Replay Promo", "type": "fixed", "Discount": 1.0},
	})
	if err != nil {
		t.Fatal(err)
	}

	params := saleParams{
		SaleID:        "sale-replay-1",
		TenantID:      "tenant-test",
		CompanyID:     "company-test",
		AppliedPromos: AppliedPromos,
	}

	if err := svc.claimAppliedPromotions(ctx, crud.NewCRUDPort(repo), params); err != nil {
		t.Fatalf("first claim failed: %v", err)
	}
	if err := svc.claimAppliedPromotions(ctx, crud.NewCRUDPort(repo), params); err != nil {
		t.Fatalf("replay claim failed: %v", err)
	}

	promos, _, lerr := mock.List(ctx, "Promotion", map[string]any{"id": "promo-replay"}, 1, 0)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if got := numericValue(t, promos[0]["current_uses"]); got != 1 {
		t.Fatalf("current_uses=%v want 1 after replay", got)
	}

	claims, _, cerr := mock.List(ctx, "SalePromotionClaim", map[string]any{"sale_id": "sale-replay-1"}, 10, 0)
	if cerr != nil {
		t.Fatal(cerr)
	}
	if len(claims) != 1 {
		t.Fatalf("claim rows=%d want 1", len(claims))
	}
}

// TestProcessSaleTransaction_PromotionClaimResumeSkipsReplay ensures resume skips claim
// when sale_promotion_claims already exist even if stock is not fully applied.
func TestProcessSaleTransaction_PromotionClaimResumeSkipsReplay(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{
		"id": "prod-resume", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Item", "price": 10.0, "sku": "R1", "allow_negative_stock": true,
	})
	mock.Seed("Warehouse", map[string]any{
		"id": "wh-resume", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	mock.Seed("StockLevel", map[string]any{
		"id": "sl-resume", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-resume", "warehouse_id": "wh-resume",
		"quantity_on_hand": 5.0, "quantity_available": 5.0, "quantity_reserved": 0.0,
	})
	mock.Seed("Promotion", map[string]any{
		"id": "promo-resume", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Resume Promo", "status": "active", "max_uses": 5.0, "current_uses": 0.0,
	})

	repo := &lockingPromoRepo{MockEntityRepository: mock, stockMu: &sync.Mutex{}, promoMu: &sync.Mutex{}}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(repo))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    lockingTxManager{},
	}), newMockSaleStore(repo.MockEntityRepository))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	svc.(*DefaultService).deps.Registry.Register(plugincaps.CapTaxCalculation, mockZeroTaxPort{})
	svc.(*DefaultService).deps.Registry.Register(plugincaps.CapWorkflow, mockWorkflowPort{})

	AppliedPromos, _ := json.Marshal([]map[string]any{
		{"promotion_id": "promo-resume", "promotion_name": "Resume Promo", "type": "fixed", "Discount": 1.0},
	})

	def, ok := svc.(*DefaultService)
	if !ok {
		t.Fatal("expected *DefaultService")
	}

	params, _, err := def.parseSaleParams(ctx, types.ProcessSaleRequest{
		SessionID: testSessionID,
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-resume", Quantity: 1.0, UnitPrice: decimal.NewFromFloat(10.0)},
		},
		Subtotal:      decimal.NewFromFloat(10.0),
		Discount:      decimal.NewFromFloat(1.0),
		Total:         decimal.NewFromFloat(9.0),
		PaymentMethod: "cash",
		WarehouseID:   "wh-resume",
		AppliedPromos: json.RawMessage(AppliedPromos),
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := def.claimAppliedPromotions(ctx, crud.NewCRUDPort(repo), params); err != nil {
		t.Fatal(err)
	}

	if err := def.claimAppliedPromotions(ctx, crud.NewCRUDPort(repo), params); err != nil {
		t.Fatal(err)
	}
	promos, _, _ := mock.List(ctx, "Promotion", map[string]any{"id": "promo-resume"}, 1, 0)
	if got := numericValue(t, promos[0]["current_uses"]); got != 1 {
		t.Fatalf("current_uses=%v want 1", got)
	}
}
