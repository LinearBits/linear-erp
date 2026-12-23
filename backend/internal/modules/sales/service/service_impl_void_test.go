package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type pagedVoidReturnCRUD struct {
	plugincaps.CRUDPort
	secondStatus string
	secondVoided bool
	offsets      []int32
}

func (p *pagedVoidReturnCRUD) List(_ context.Context, entity string, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity != "Return" {
		return nil, 0, nil
	}
	p.offsets = append(p.offsets, offset)
	if offset == 0 {
		rows := make([]map[string]any, limit)
		for i := range rows {
			rows[i] = map[string]any{"status": "voided"}
		}
		return rows, int64(limit) + 1, nil
	}
	return []map[string]any{{"status": p.secondStatus, "voided": p.secondVoided}}, int64(limit) + 1, nil
}

func TestSaleHasActiveReturnsScansBeyondFirstPage(t *testing.T) {
	for _, status := range []string{"completed", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			repo := &pagedVoidReturnCRUD{secondStatus: status}
			hasReturns, err := (&DefaultService{}).saleHasActiveReturns(context.Background(), repo, "t1", "c1", "sale-1")
			if err != nil || hasReturns != (status == "completed") || len(repo.offsets) != 2 || repo.offsets[1] != 100 {
				t.Fatalf("hasReturns=%v offsets=%v err=%v", hasReturns, repo.offsets, err)
			}
		})
	}
	t.Run("completed but voided", func(t *testing.T) {
		repo := &pagedVoidReturnCRUD{secondStatus: "completed", secondVoided: true}
		hasReturns, err := (&DefaultService{}).saleHasActiveReturns(context.Background(), repo, "t1", "c1", "sale-1")
		if err != nil || hasReturns || len(repo.offsets) != 2 {
			t.Fatalf("hasReturns=%v offsets=%v err=%v", hasReturns, repo.offsets, err)
		}
	})
}

func TestReverseCustomerCreditIncludesAllSaleCharges(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for i := 0; i < 101; i++ {
		repo.Seed("CustomerTransaction", map[string]any{
			"id": fmt.Sprintf("charge-%d", i), "tenant_id": "t1", "company_id": "c1",
			"reference_type": "sale", "reference_id": "sale-1", "transaction_type": "charge", "amount": 1.0,
		})
	}
	port := crud.NewCRUDPort(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &DefaultService{receivables: newFakeReceivables(port)}
	if err := svc.reverseCustomerCredit(ctx, port, "t1", "c1", "sale-1", "customer-1", time.Now()); err != nil {
		t.Fatal(err)
	}
	rows, _, err := port.List(ctx, "CustomerTransaction", map[string]any{
		"reference_type": "account_sale_void", "reference_id": "sale-1",
	}, 2, 0)
	if err != nil || len(rows) != 1 || conv.ToFloat64(rows[0]["amount"]) != -101 {
		t.Fatalf("void reversal rows=%v err=%v, want one for -101", rows, err)
	}
}

func TestLoadSalePaymentTendersRejectsMalformedCompletedPayment(t *testing.T) {
	for _, tc := range []struct {
		name   string
		amount any
		method string
	}{
		{"invalid amount", "invalid", "cash"},
		{"missing amount", nil, "cash"},
		{"nonfinite amount", math.NaN(), "cash"},
		{"negative amount", -10.0, "cash"},
		{"zero amount", 0.0, "cash"},
		{"missing method", 10.0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Payment", map[string]any{
				"id": "p1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale",
				"reference_id": "s1", "payment_type": "sale_payment", "status": "completed",
				"payment_method": tc.method, "amount": tc.amount,
			})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			if _, err := loadSalePaymentTenders(ctx, crud.NewCRUDPort(repo), "t1", "c1", "s1"); !isValidationErr(err) {
				t.Fatalf("malformed completed payment was accepted: %v", err)
			}
		})
	}
}

func TestDefaultService_VoidSale_NotFound(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		crudPort := crud.NewCRUDPort(repo)
		registerTestLookupPorts(r, crudPort)
		return r
	}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "manager"})

	_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "non-existent"})
	if err == nil {
		t.Fatal("expected error for non-existent sale")
	}
}

func TestDefaultService_VoidSale_AlreadyVoided(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id":         "s1",
		"status":     "voided",
		"tenant_id":  "t1",
		"company_id": "c1",
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		crudPort := crud.NewCRUDPort(repo)
		registerTestLookupPorts(r, crudPort)
		return r
	}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager"})

	// A retried void (first response lost) succeeds without voiding twice.
	res, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "s1"})
	if err != nil || !res.AlreadyVoided {
		t.Fatalf("retried void = %+v, %v; want already_voided success", res, err)
	}
}

// A closed session's sale is refused as a void before a supervisor is asked
// to approve one (it is returned instead).
func TestDefaultService_VoidSale_ClosedSessionRefusedBeforeApproval(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "status": "completed", "tenant_id": "t1", "company_id": "c1", "total": 10.0, "session_id": "sess1",
	})
	repo.Seed("CashierSession", map[string]any{"id": "sess1", "tenant_id": "t1", "company_id": "c1", "status": "closed"})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		registerTestLookupPorts(r, crud.NewCRUDPort(repo))
		return r
	}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})

	_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "s1"})
	if apperr.HTTPStatus(err) != 409 {
		t.Fatalf("void of a closed session's sale = %v, want 409 session_closed", err)
	}
}

func TestDefaultService_VoidSale_RefusesSaleOutsideASession(t *testing.T) {
	for name, sessionID := range map[string]string{"no session": "", "missing session": "gone"} {
		t.Run(name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Sale", map[string]any{
				"id": "s1", "status": "completed", "tenant_id": "t1", "company_id": "c1", "total": 10.0, "session_id": sessionID,
			})
			svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
				r := pluginkit.NewServiceRegistry()
				registerTestLookupPorts(r, crud.NewCRUDPort(repo))
				return r
			}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo))
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager", UserID: "u1"})

			_, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "s1"})
			if apperr.HTTPStatus(err) != 409 {
				t.Fatalf("void of a sale outside a session = %v, want 409", err)
			}
			if sale, _ := repo.Get(ctx, "Sale", "s1"); sale["status"] != "completed" {
				t.Fatalf("sale status = %v, want completed", sale["status"])
			}
		})
	}
}

func TestDefaultService_VoidSale_Success(t *testing.T) {
	repo := testutil.NewMockEntityRepository()

	// Seed entities needed for void
	repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Sale", map[string]any{
		"id":             "s1",
		"status":         "completed",
		"tenant_id":      "t1",
		"company_id":     "c1",
		"total":          100.0,
		"session_id":     "sess1",
		"payment_method": "cash",
		"customer_id":    "cust1",
		"items": []any{
			map[string]any{
				"product_id":   "p1",
				"quantity":     2.0,
				"warehouse_id": "w1",
			},
		},
	})
	repo.Seed("CustomerTransaction", map[string]any{
		"id":               "tx1",
		"reference_id":     "s1",
		"reference_type":   "sale",
		"transaction_type": "charge",
		"amount":           100.0,
		"tenant_id":        "t1",
		"company_id":       "c1",
	})
	repo.Seed("Customer", map[string]any{
		"id":              "cust1",
		"tenant_id":       "t1",
		"company_id":      "c1",
		"account_balance": 100.0,
	})
	repo.Seed("Invoice", map[string]any{
		"id": "inv1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "sent", "total": 100.0, "balance_due": 100.0,
	})
	seedSaleTenders(repo, "s1", "account_credit", 100, nil)
	// The sale's own stock movement is what the void puts back.
	repo.Seed("StockMovement", map[string]any{
		"id": "m1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity": -2.0, "unit_cost": 3.0, "movement_type": "sale", "reference_type": "sale", "reference_id": "s1",
	})
	repo.Seed("CashierSession", map[string]any{
		"id":         "sess1",
		"tenant_id":  "t1",
		"company_id": "c1",
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		crudPort := crud.NewCRUDPort(repo)
		registerTestLookupPorts(r, crudPort)
		return r
	}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager", UserID: "u-manager"})

	res, err := svc.VoidSale(ctx, types.VoidSaleRequest{
		SaleID: "s1",
		Reason: "Customer requested cancel",
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if !res.Success {
		t.Fatal("expected response to be successful")
	}

	// Verify sale is marked voided
	sale, _ := repo.Get(ctx, "Sale", "s1")
	if sale["status"] != "voided" {
		t.Errorf("expected sale status voided, got %v", sale["status"])
	}
	if sale["void_reason"] != "Customer requested cancel" {
		t.Errorf("expected void reason, got %v", sale["void_reason"])
	}
	if sale["voided"] != true || sale["voided_at"] == nil || sale["voided_by_id"] != "u-manager" {
		t.Errorf("void marks: voided=%v voided_at=%v voided_by_id=%v", sale["voided"], sale["voided_at"], sale["voided_by_id"])
	}

	// Verify stock restored via CapInventoryStock (no parallel StockMovement CRUD on void path).
	levels, _, _ := repo.List(ctx, "StockLevel", map[string]any{"product_id": "p1", "warehouse_id": "w1"}, 1, 0)
	if len(levels) != 1 {
		t.Fatalf("expected stock level row after void restore, got %d", len(levels))
	} else if conv.ToFloat64(levels[0]["quantity_on_hand"]) != 2.0 {
		t.Errorf("expected restored quantity_on_hand 2, got %v", levels[0]["quantity_on_hand"])
	}

	// Verify Void Payment
	payments, _, _ := repo.List(ctx, "Payment", map[string]any{"reference_id": "s1", "payment_type": "void_reversal"}, 10, 0)
	if len(payments) != 1 {
		t.Errorf("expected 1 payment reversal, got %d", len(payments))
	} else if payments[0]["amount"] != 100.0 || payments[0]["direction"] != "out" {
		t.Errorf("expected an outgoing payment reversal of 100, got %v %v", payments[0]["direction"], payments[0]["amount"])
	}

	// Verify CustomerTransaction reversal
	txns, _, _ := repo.List(
		ctx,
		"CustomerTransaction",
		map[string]any{"reference_id": "s1", "transaction_type": "void_reversal"},
		10,
		0,
	)
	if len(txns) != 1 {
		t.Errorf("expected 1 customer transaction reversal, got %d", len(txns))
	} else if txns[0]["amount"] != -100.0 || txns[0]["reference_type"] != "account_sale_void" {
		t.Errorf("expected account_sale_void customer tx reversal of -100, got %v/%v", txns[0]["reference_type"], txns[0]["amount"])
	}
}

func TestVoidSaleSplitTenders(t *testing.T) {
	repo := testutil.NewMockEntityRepository()

	repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1"})
	// Split sale: 60 cash + 40 store_credit = 100 total.
	repo.Seed("Sale", map[string]any{
		"id":             "s1",
		"status":         "completed",
		"tenant_id":      "t1",
		"company_id":     "c1",
		"total":          100.0,
		"session_id":     "sess1",
		"payment_method": "split",
		"customer_id":    "cust1",
		"items": []any{
			map[string]any{
				"product_id":   "p1",
				"quantity":     1.0,
				"warehouse_id": "w1",
			},
		},
	})
	seedSaleTenders(repo, "s1", "split", 100, map[string]any{"split_payments": []any{
		map[string]any{"method": "cash", "amount": 60.0},
		map[string]any{"method": "store_credit", "amount": 40.0},
	}})
	repo.Seed("CashierSession", map[string]any{
		"id":         "sess1",
		"tenant_id":  "t1",
		"company_id": "c1",
	})
	// Customer must exist so the void's store-credit restore can increment the
	// account balance (mirroring the checkout debit).
	repo.Seed("Customer", map[string]any{
		"id":              "cust1",
		"tenant_id":       "t1",
		"company_id":      "c1",
		"account_balance": 0.0,
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		crudPort := crud.NewCRUDPort(repo)
		registerTestLookupPorts(r, crudPort)
		return r
	}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager"})

	res, err := svc.VoidSale(ctx, types.VoidSaleRequest{SaleID: "s1", Reason: "split void"})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if !res.Success {
		t.Fatal("expected response to be successful")
	}

	// One reversal Payment per tender, each negative and method-specific.
	payments, _, _ := repo.List(ctx, "Payment", map[string]any{"reference_id": "s1", "payment_type": "void_reversal"}, 10, 0)
	if len(payments) != 2 {
		t.Fatalf("expected 2 per-tender reversal payments, got %d", len(payments))
	}
	byMethod := map[string]float64{}
	for _, p := range payments {
		if p["payment_type"] != "void_reversal" {
			t.Errorf("expected void_reversal payment, got %v", p["payment_type"])
		}
		byMethod[crud.Stringify(p["payment_method"])] = conv.ToFloat64(p["amount"])
	}
	if byMethod["cash"] != 60.0 {
		t.Errorf("expected cash reversal 60, got %v", byMethod["cash"])
	}
	if byMethod["store_credit"] != 40.0 {
		t.Errorf("expected store_credit reversal 40, got %v", byMethod["store_credit"])
	}

	// Store credit restored as a positive customer transaction.
	txns, _, _ := repo.List(ctx, "CustomerTransaction", map[string]any{
		"reference_id":     "s1",
		"transaction_type": "store_credit_void_reversal",
	}, 10, 0)
	if len(txns) != 1 {
		t.Fatalf("expected 1 store-credit restore txn, got %d", len(txns))
	}
	if conv.ToFloat64(txns[0]["amount"]) != 40.0 || txns[0]["reference_type"] != "sale_void" {
		t.Errorf("expected sale_void store credit restore +40, got %v/%v", txns[0]["reference_type"], txns[0]["amount"])
	}
}

// Lines that moved no stock at sale time (services, gift cards) have no
// movement, so a void puts nothing back and needs no warehouse.
func TestRestoreVoidStock_NothingMovedRestoresNothing(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "status": "completed", "tenant_id": "t1", "company_id": "c1",
		"items": []any{map[string]any{"product_id": "svc-1", "quantity": 1.0}},
	})
	write := &recordingStockWrite{}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		crudPort := crud.NewCRUDPort(repo)
		registerTestLookupPorts(r, crudPort)
		return r
	}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo)).(*DefaultService)
	svc.inventoryWrite = write
	ctx := context.Background()

	sale, _ := repo.Get(ctx, "Sale", "s1")
	if err := svc.restoreVoidStock(ctx, crud.NewCRUDPort(repo), sale, "t1", "c1", "s1", "reason", time.Now()); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if len(write.reqs) != 0 {
		t.Fatalf("stock updates = %+v, want none", write.reqs)
	}
}

// The Stock Movements page is searched by document number. A void's and a
// return's movements carry the number of the sale and of the return.
func TestVoidAndReturnStockMovementsCarryTheDocumentNumber(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "sale_number": "S-000042", "status": "completed", "tenant_id": "t1", "company_id": "c1",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 2.0}},
	})
	repo.Seed("StockMovement", map[string]any{
		"id": "m1", "tenant_id": "t1", "company_id": "c1", "movement_type": "sale", "reference_type": "sale", "reference_id": "s1",
		"product_id": "p1", "warehouse_id": "wh-1", "quantity": -2.0, "unit_cost": 5.0,
	})
	write := &recordingStockWrite{}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		registerTestLookupPorts(r, crud.NewCRUDPort(repo))
		return r
	}(), TxMgr: &stubTxManager{}}), newMockSaleStore(repo)).(*DefaultService)
	svc.inventoryWrite = write
	ctx := context.Background()

	sale, _ := repo.Get(ctx, "Sale", "s1")
	if err := svc.restoreVoidStock(ctx, crud.NewCRUDPort(repo), sale, "t1", "c1", "s1", "reason", time.Now()); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if err := svc.restockReturnLines(ctx, "t1", "c1", "ret-1", "RET-000007", "wh-1", []returnCostLine{{ProductID: "p1", Quantity: 1, UnitCost: 5, CostKnown: true}}, time.Time{}); err != nil {
		t.Fatalf("restock: %v", err)
	}
	if len(write.reqs) != 2 || len(write.reqs[0].Items) != 1 || len(write.reqs[1].Items) != 1 {
		t.Fatalf("stock updates = %+v, want the void and the return", write.reqs)
	}
	if void := write.reqs[0].Items[0]; void.MovementType != "void_reversal" || void.Delta != 2 || void.ReferenceNumber != "S-000042" {
		t.Fatalf("void movement = %+v, want +2 under the sale number", void)
	}
	if ret := write.reqs[1].Items[0]; ret.MovementType != "return_restock" || ret.ReferenceID != "ret-1" || ret.ReferenceNumber != "RET-000007" {
		t.Fatalf("return movement = %+v, want the return id and number", ret)
	}
	// Both come back at the cost they left at, zero included.
	if !write.reqs[0].Items[0].UnitCostProvided || !write.reqs[1].Items[0].UnitCostProvided {
		t.Fatalf("void %+v and return %+v, want their costs marked as given", write.reqs[0].Items[0], write.reqs[1].Items[0])
	}
}

type recordingStockWrite struct {
	reqs []plugincaps.StockUpdateRequest
}

func (r *recordingStockWrite) AtomicStockUpdate(_ context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	r.reqs = append(r.reqs, req)
	return plugincaps.StockUpdateResult{}, nil
}

func TestVerifyVoidApprover_RequiresApproverID(t *testing.T) {
	svc := &DefaultService{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if approved(svc, ctx, types.VoidSaleRequest{}) {
		t.Fatal("expected false when no approver id")
	}
}

func approved(svc *DefaultService, ctx context.Context, req types.VoidSaleRequest) bool {
	ok, _ := svc.checkVoidApprover(ctx, req)
	return ok
}

func mintVoidApprovalToken(t *testing.T, approverID string) string {
	t.Helper()
	approval.SetSigningSecret("void-test-secret-material-32-chars!!")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	tok, err := approval.Issue(approverID, "t1", "c1", approval.Binding{Action: approval.ActionVoidSale, ResourceID: "sale-1"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestVerifyVoidApprover_AllowsWhenAuthPortApproves(t *testing.T) {
	r := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: depstest.Complete(pluginkit.ServiceDeps{Registry: r}), auth: stubAuthPort{allowed: true}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	tok := mintVoidApprovalToken(t, "manager-42")
	if !approved(svc, ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok}) {
		t.Fatal("expected true for a valid approval token whose approver holds sale.void")
	}
}

// A cashier cannot approve their own void, as with discounts.
func TestVerifyVoidApprover_RejectsSelfApproval(t *testing.T) {
	r := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: depstest.Complete(pluginkit.ServiceDeps{Registry: r}), auth: stubAuthPort{allowed: true}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "manager-42"})
	tok := mintVoidApprovalToken(t, "manager-42")
	ok, err := svc.checkVoidApprover(ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok})
	if ok || apperr.HTTPStatus(err) != 403 {
		t.Fatalf("self-approved void: ok=%v err=%v, want a 403 refusal", ok, err)
	}
}

func TestVerifyVoidApprover_RejectsTokenForOtherSaleOrAction(t *testing.T) {
	r := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: depstest.Complete(pluginkit.ServiceDeps{Registry: r}), auth: stubAuthPort{allowed: true}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	tok := mintVoidApprovalToken(t, "manager-42")
	if approved(svc, ctx, types.VoidSaleRequest{SaleID: "sale-2", ApprovalToken: tok}) {
		t.Fatal("a void approved for one sale must not void another")
	}
	other, err := approval.Issue("manager-42", "t1", "c1", approval.Binding{Action: approval.ActionOpenSession, ResourceID: "sale-1"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if approved(svc, ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: other}) {
		t.Fatal("an approval for another action must not approve a void")
	}
	if !approved(svc, ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok}) {
		t.Fatal("a rejected mismatch must leave the token usable for its own sale")
	}
	if approved(svc, ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok}) {
		t.Fatal("a void approval must be single-use")
	}
}

func TestVerifyVoidApprover_RejectsTokenForOtherCompany(t *testing.T) {
	r := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: depstest.Complete(pluginkit.ServiceDeps{Registry: r}), auth: stubAuthPort{allowed: true}}
	tok := mintVoidApprovalToken(t, "manager-42")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	if approved(svc, ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok}) {
		t.Fatal("a token minted for another company must be rejected")
	}
}

type stubAuthPort struct {
	allowed bool
}

var errAuthDenied = errors.New("auth denied")

func (s stubAuthPort) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: s.allowed}
}

func (s stubAuthPort) CheckPermission(_ context.Context, _, _ string) error {
	if !s.allowed {
		return errAuthDenied
	}
	return nil
}

func (s stubAuthPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	if err := s.CheckPermission(ctx, resource, action); err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return plugincaps.RoleLimits{CanVoidSale: s.allowed, CanRefund: s.allowed, CanAdjustStock: s.allowed}, nil
}

func (s stubAuthPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (s stubAuthPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return true
}

func (s stubAuthPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (s stubAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (s stubAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

// A refused approval must say so: an approval for another sale, or an
// approver without void rights, gets an actionable
// Forbidden instead of a bare "role does not allow voiding sales".
func TestCheckVoidApprover_ExplainsRefusedApproval(t *testing.T) {
	r := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: depstest.Complete(pluginkit.ServiceDeps{Registry: r}), auth: stubAuthPort{allowed: true}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mintVoidApprovalToken(t, "manager-42")

	if ok, err := svc.checkVoidApprover(ctx, types.VoidSaleRequest{SaleID: "sale-1"}); ok || err != nil {
		t.Fatalf("no token: ok=%v err=%v, want false, nil", ok, err)
	}
	otherSale, err := approval.Issue("manager-42", "t1", "c1", approval.Binding{Action: approval.ActionVoidSale, ResourceID: "sale-2"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ok, err := svc.checkVoidApprover(ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: otherSale})
	if ok || err == nil || !strings.Contains(err.Error(), "different operation") {
		t.Fatalf("token for another sale: ok=%v err=%v", ok, err)
	}

	denied := &DefaultService{deps: depstest.Complete(pluginkit.ServiceDeps{Registry: func() pluginkit.ServiceRegistry {
		reg := pluginkit.NewServiceRegistry()
		return reg
	}()}), auth: stubAuthPort{allowed: false}}
	tok := mintVoidApprovalToken(t, "cashier-7")
	ok, err = denied.checkVoidApprover(ctx, types.VoidSaleRequest{SaleID: "sale-1", ApprovalToken: tok})
	if ok || err == nil || !strings.Contains(err.Error(), "approving supervisor") {
		t.Fatalf("approver without void rights: ok=%v err=%v", ok, err)
	}
}
