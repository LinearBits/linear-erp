package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// appsOffRegistry answers as a shop with the gift cards and loyalty apps off:
// those capabilities resolve to unavailable.
type appsOffRegistry struct{ pluginkit.ServiceRegistry }

func (r appsOffRegistry) Get(ctx context.Context, capability string) (any, error) {
	if capability == plugincaps.CapGiftCard || capability == plugincaps.CapLoyaltyPoints {
		return nil, pluginkit.ErrNotFound
	}
	return r.ServiceRegistry.Get(ctx, capability)
}

func voidWithAppsOff(t *testing.T, method string, items ...map[string]any) error {
	t.Helper()
	return voidSaleWithAppsOff(t, method, nil, items...)
}

func voidSaleWithAppsOff(t *testing.T, method string, rawPayload map[string]any, items ...map[string]any) error {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1"})
	sale := map[string]any{
		"id": "s1", "status": "completed", "tenant_id": "t1", "company_id": "c1", "total": 40.0,
		"session_id": "sess1", "payment_method": method, "customer_id": "cust1", "items": items,
	}
	if rawPayload != nil {
		sale["raw_payload"] = rawPayload
	}
	repo.Seed("Sale", sale)
	repo.Seed("Customer", map[string]any{"id": "cust1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CashierSession", map[string]any{"id": "sess1", "tenant_id": "t1", "company_id": "c1"})
	seedSaleTenders(repo, "s1", method, 40, nil)

	crudPort := crud.NewCRUDPort(repo)
	reg := pluginkit.NewServiceRegistry()
	registerTestLookupPorts(reg, crudPort)
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crudPort, Registry: appsOffRegistry{reg}, TxMgr: &stubTxManager{},
	}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager", UserID: "u-manager"})
	_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "s1", Reason: "Rung up twice"})
	return err
}

// A shop without the gift cards and loyalty apps voids a customer's cash sale:
// the sale used neither, so there is nothing of theirs to give back.
func TestVoidSale_WithGiftCardsAndLoyaltyOff(t *testing.T) {
	if err := voidWithAppsOff(t, "cash"); err != nil {
		t.Fatalf("void: %v", err)
	}
}

// A sale paid by gift card cannot be voided while the app that refunds the
// card is off: the void says so instead of keeping the customer's money.
func TestVoidSale_GiftCardTenderNeedsTheApp(t *testing.T) {
	err := voidWithAppsOff(t, tenderMethodGiftCard)
	if err == nil || !strings.Contains(err.Error(), "Gift cards") {
		t.Fatalf("err = %v, want the gift cards app named", err)
	}
}

// Points spent on a sale go back only through the loyalty app.
func TestVoidSale_PointsTenderNeedsTheApp(t *testing.T) {
	err := voidWithAppsOff(t, tenderMethodLoyaltyPoints)
	if err == nil || !strings.Contains(err.Error(), "Loyalty") {
		t.Fatalf("err = %v, want the loyalty app named", err)
	}
}

// A sale that sold a gift card keeps the card live unless the app voids it.
func TestVoidSale_SoldGiftCardNeedsTheApp(t *testing.T) {
	err := voidWithAppsOff(t, "cash", map[string]any{"product_id": "gc", "sku": systemGiftCardSKU, "is_gift_card": true, "quantity": 1.0})
	if err == nil || !strings.Contains(err.Error(), "Gift cards") {
		t.Fatalf("err = %v, want the gift cards app named", err)
	}
}

// A gift card tender spelled another way (an older or imported sale) still
// counts as a gift card the void must refund.
func TestVoidSale_GiftCardTenderInAnotherSpellingNeedsTheApp(t *testing.T) {
	err := voidWithAppsOff(t, "Gift Card")
	if err == nil || !strings.Contains(err.Error(), "Gift cards") {
		t.Fatalf("err = %v, want the gift cards app named", err)
	}
}

// Points recorded in the sale's payment details count even without a points tender row.
func TestVoidSale_PointsInPaymentDetailsNeedTheApp(t *testing.T) {
	err := voidSaleWithAppsOff(t, "cash", map[string]any{
		"payment_details": map[string]any{"loyalty": map[string]any{"points_redeemed": 50.0}},
	})
	if err == nil || !strings.Contains(err.Error(), "Loyalty") {
		t.Fatalf("err = %v, want the loyalty app named", err)
	}
}
