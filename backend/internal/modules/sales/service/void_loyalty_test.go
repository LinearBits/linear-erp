package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func newVoidTestService(t *testing.T, repo *testutil.MockEntityRepository) *DefaultService {
	t.Helper()
	r := pluginkit.NewServiceRegistry()
	crudPort := crud.NewCRUDPort(repo)
	registerTestLookupPorts(r, crudPort)
	return newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: r, TxMgr: &stubTxManager{}}), newMockSaleStore(repo)).(*DefaultService)
}

func seedVoidableSale(repo *testutil.MockEntityRepository, extra map[string]any) {
	sale := map[string]any{
		"id":             "s1",
		"status":         "completed",
		"tenant_id":      "t1",
		"company_id":     "c1",
		"total":          100.0,
		"payment_method": "split",
		"customer_id":    "cust1",
		"warehouse_id":   "w-register",
		"session_id":     "sess-open",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 1.0},
		},
	}
	for k, v := range extra {
		sale[k] = v
	}
	repo.Seed("Warehouse", map[string]any{"id": "w-register", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Warehouse", map[string]any{"id": "w-sold", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Sale", sale)
	repo.Seed("CashierSession", map[string]any{"id": "sess-open", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	repo.Seed("Customer", map[string]any{"id": "cust1", "tenant_id": "t1", "company_id": "c1", "account_balance": 0.0})
}

func voidCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager"})
}

// TestVoidSale_ReversesRecordedTenders checks that the void reverses the
// checkout Payment rows, keeps a card reversal pending (no gateway refund is
// issued), gives gift-card value and redeemed points back through their
// modules, voids the sale's invoice and restocks the warehouse the sale
// deducted from.
func TestVoidSale_ReversesRecordedTenders(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedVoidableSale(repo, nil)
	for i, p := range []struct {
		method string
		amount float64
	}{{"cash", 40}, {"credit_card", 30}, {"gift_card", 20}, {"loyalty_points", 10}} {
		repo.Seed("Payment", map[string]any{
			"id": "pay" + string(rune('a'+i)), "tenant_id": "t1", "company_id": "c1",
			"payment_type": "sale_payment", "reference_type": "sale", "reference_id": "s1",
			"payment_method": p.method, "amount": p.amount, "status": "completed",
		})
	}
	repo.Seed("GiftCard", map[string]any{"id": "gc1", "tenant_id": "t1", "company_id": "c1", "current_balance": 0.0})
	repo.Seed("GiftCardTransaction", map[string]any{
		"id": "gct1", "tenant_id": "t1", "company_id": "c1", "gift_card_id": "gc1",
		"transaction_type": "REDEEM", "amount": -20.0, "reference_type": "sale", "reference_id": "s1:gc1",
	})
	repo.Seed("LoyaltyAccount", map[string]any{"id": "la1", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust1", "total_points": 5.0})
	repo.Seed("LoyaltyLedger", map[string]any{
		"id": "lt1", "tenant_id": "t1", "customer_id": "cust1", "points": -1000.0,
		"transaction_type": "redeem", "reference_type": "sale", "reference_id": "s1",
	})
	repo.Seed("Invoice", map[string]any{
		"id": "inv1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "paid", "balance_due": 0.0,
	})
	repo.Seed("StockMovement", map[string]any{
		"id": "sm1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1", "movement_type": "sale",
		"product_id": "p1", "warehouse_id": "w-sold", "quantity": -1.0,
	})

	svc := newVoidTestService(t, repo)
	ctx := voidCtx()
	if _, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "s1", Reason: "wrong items"}); err != nil {
		t.Fatalf("VoidSale: %v", err)
	}

	reversals, _, _ := repo.List(ctx, "Payment", map[string]any{"reference_id": "s1", "payment_type": "void_reversal"}, 10, 0)
	byMethod := map[string]map[string]any{}
	for _, p := range reversals {
		byMethod[crud.Stringify(p["payment_method"])] = p
	}
	wantStatus := map[string]string{"cash": "completed", "credit_card": "pending", "gift_card": "completed", "loyalty_points": "completed"}
	wantAmount := map[string]float64{"cash": 40, "credit_card": 30, "gift_card": 20, "loyalty_points": 10}
	if len(byMethod) != len(wantStatus) {
		t.Fatalf("reversal rows = %d (%v), want %d", len(byMethod), reversals, len(wantStatus))
	}
	for method, status := range wantStatus {
		row := byMethod[method]
		if row["status"] != status || conv.ToFloat64(row["amount"]) != wantAmount[method] {
			t.Errorf("%s reversal = %v/%v, want %v/%v", method, row["status"], row["amount"], status, wantAmount[method])
		}
	}

	card, _ := repo.Get(ctx, "GiftCard", "gc1")
	if conv.ToFloat64(card["current_balance"]) != 20 {
		t.Errorf("gift card balance = %v, want 20 restored", card["current_balance"])
	}
	acct, _ := repo.Get(ctx, "LoyaltyAccount", "la1")
	if conv.ToFloat64(acct["total_points"]) != 1005 {
		t.Errorf("loyalty points = %v, want 1005 (redeemed points returned)", acct["total_points"])
	}
	inv, _ := repo.Get(ctx, "Invoice", "inv1")
	if inv["status"] != "voided" {
		t.Errorf("invoice status = %v, want voided", inv["status"])
	}
	sold, _, _ := repo.List(ctx, "StockLevel", map[string]any{"product_id": "p1", "warehouse_id": "w-sold"}, 1, 0)
	if len(sold) != 1 || conv.ToFloat64(sold[0]["quantity_on_hand"]) != 1 {
		t.Errorf("stock was not restored to the warehouse the sale deducted from: %v", sold)
	}
	if other, _, _ := repo.List(ctx, "StockLevel", map[string]any{"warehouse_id": "w-register"}, 1, 0); len(other) != 0 {
		t.Errorf("stock restored into the register's current warehouse: %v", other)
	}
}

func TestVoidSale_RejectsSalesThatAreNotCompleted(t *testing.T) {
	for _, status := range []string{"pending", "cancelled", "refunded", "partially_refunded", ""} {
		t.Run(status, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedVoidableSale(repo, map[string]any{"status": status})
			svc := newVoidTestService(t, repo)
			_, err := svc.VoidSale(voidCtx(), types.VoidSaleRequest{SaleID: "s1"})
			if !apperr.IsConflict(err) {
				t.Fatalf("VoidSale(%s) error = %v, want conflict", status, err)
			}
		})
	}
}

func TestVoidSale_IgnoresSaleOfAnotherCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedVoidableSale(repo, map[string]any{"company_id": "c2"})
	svc := newVoidTestService(t, repo)
	if _, err := svc.VoidSale(voidCtx(), types.VoidSaleRequest{SaleID: "s1"}); err == nil {
		t.Fatal("voided a sale that belongs to another company")
	}
}

func TestVoidSessionDeltas(t *testing.T) {
	cash, card, mobile := voidSessionDeltas([]voidTender{{"cash", 40}, {"visa", 30}, {"gift_card", 20}, {"store_credit", 5}})
	if cash != -40 || card != -30 || mobile != 0 {
		t.Fatalf("session deltas = %v/%v/%v, want -40/-30/0", cash, card, mobile)
	}
}

type failingListRepo struct {
	*testutil.MockEntityRepository
	failEntity string
}

func (f *failingListRepo) List(
	ctx context.Context, entity string, filters map[string]any, limit, offset int32,
) ([]map[string]any, int64, error) {
	if entity == f.failEntity {
		return nil, 0, apperr.Internal("forced failure", nil)
	}
	return f.MockEntityRepository.List(ctx, entity, filters, limit, offset)
}

func TestVoidSale_FailsClosedWhenPaymentsCannotBeRead(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedVoidableSale(repo, nil)
	failing := &failingListRepo{MockEntityRepository: repo, failEntity: "Payment"}
	r := pluginkit.NewServiceRegistry()
	crudPort := crud.NewCRUDPort(failing)
	registerTestLookupPorts(r, crudPort)
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: r, TxMgr: &stubTxManager{}}), newMockSaleStore(failing.MockEntityRepository))
	if _, err := svc.VoidSale(voidCtx(), types.VoidSaleRequest{SaleID: "s1"}); err == nil {
		t.Fatal("void must fail when the sale's payments cannot be read")
	}
}
