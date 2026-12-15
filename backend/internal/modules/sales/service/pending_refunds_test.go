package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type testClock struct{ now time.Time }

func (c *testClock) Now(context.Context) time.Time { return c.now }

// leanPaymentListCRUD lists payments as the entity repository does: without
// raw_payload, reference_number and currency unless named in __fields, and
// with a total only when the filters ask for one.
type leanPaymentListCRUD struct{ plugincaps.CRUDPort }

func (p leanPaymentListCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	requested, _ := filters["__fields"].([]string)
	queryFilters := make(map[string]any, len(filters))
	for key, value := range filters {
		if key != "__fields" {
			queryFilters[key] = value
		}
	}
	rows, total, err := p.CRUDPort.List(ctx, entity, queryFilters, limit, offset)
	if err != nil || entity != "Payment" {
		return rows, total, err
	}
	if filters["include_total"] != true {
		total = 0
	}
	for i, row := range rows {
		projected := make(map[string]any, len(row))
		for key, value := range row {
			if key == "raw_payload" || key == "reference_number" || key == "currency" {
				keep := false
				for _, field := range requested {
					if field == key {
						keep = true
						break
					}
				}
				if !keep {
					continue
				}
			}
			projected[key] = value
		}
		rows[i] = projected
	}
	return rows, total, nil
}

func TestListPendingRefundsRequestsReturnDetails(t *testing.T) {
	h := newReturnHarnessOn(t, permissiveAuthPort{}, testutil.NewMockEntityRepository(), func(port plugincaps.CRUDPort) plugincaps.CRUDPort {
		return leanPaymentListCRUD{port}
	})
	h.repo.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"reference_number": "INV-1", "payment_type": paymentTypeReturnRefund, "status": "pending",
		"amount": 0.001, "currency": "KWD", "payment_method": "card",
		"raw_payload": map[string]any{"return_id": "r1", "return_number": "RET-1"},
	})
	list, err := h.svc.ListPendingRefunds(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ListPendingRefundsRequest{})
	if err != nil || len(list.Items) != 1 || list.Total != 1 {
		t.Fatalf("pending refunds = %+v, %v; want one item and a total of 1", list, err)
	}
	item := list.Items[0]
	if item.Currency != "KWD" || item.ReturnID != "r1" || item.ReturnNumber != "RET-1" || item.SaleNumber != "INV-1" {
		t.Fatalf("pending refund lost payment details: %+v", item)
	}
}

func TestSaleRefundHistoryRequestsStoredPayload(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"payment_type": paymentTypeReturnRefund, "status": "completed", "amount": 10.0, "payment_method": "gift_card",
		"raw_payload": map[string]any{"gift_cards": []any{map[string]any{"key": "g1", "amount": 10.0}}},
	})
	port := leanPaymentListCRUD{crud.NewCRUDPort(repo)}
	var svc DefaultService
	history, err := svc.loadSaleRefundHistory(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), port, "t1", "c1", map[string]any{"id": "s1", "currency": "USD"})
	if err != nil || history.reloaded["g1"] != 10 {
		t.Fatalf("prior return history = %+v, %v", history, err)
	}
}

type refundFixture struct {
	repo *testutil.MockEntityRepository
	svc  *DefaultService
	ctx  context.Context
}

func newRefundFixture(t *testing.T, saleID, method string, paymentDetails map[string]any) *refundFixture {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1"})
	sale := map[string]any{
		"id":             saleID,
		"status":         "completed",
		"tenant_id":      "t1",
		"company_id":     "c1",
		"total":          50.0,
		"currency":       "USD",
		"invoice_number": "INV-" + saleID,
		"payment_method": method,
		"items":          []any{map[string]any{"product_id": "p1", "quantity": 1.0, "warehouse_id": "w1"}},
		"session_id":     "sess-open",
	}
	repo.Seed("CashierSession", map[string]any{"id": "sess-open", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	if paymentDetails != nil {
		sale["raw_payload"] = map[string]any{"payment_details": paymentDetails}
	}
	repo.Seed("Sale", sale)
	seedSaleTenders(repo, saleID, method, 50, paymentDetails)
	reg := pluginkit.NewServiceRegistry()
	crudPort := crud.NewCRUDPort(repo)
	registerTestLookupPorts(reg, crudPort)
	clock := &testClock{now: time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: reg, TxMgr: &stubTxManager{}, Clock: clock}), newMockSaleStore(repo)).(*DefaultService)
	registerSaleTaxCaps(svc, crudPort)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager", UserID: "u1"})
	return &refundFixture{repo: repo, svc: svc, ctx: ctx}
}

func (f *refundFixture) void(t *testing.T, saleID string) {
	t.Helper()
	if _, err := f.svc.VoidSale(f.ctx, types.VoidSaleRequest{SaleID: saleID, Reason: "test"}); err != nil {
		t.Fatalf("void: %v", err)
	}
}

func (f *refundFixture) reversals(t *testing.T, saleID string) []map[string]any {
	t.Helper()
	rows, _, err := f.repo.List(f.ctx, "Payment", map[string]any{"reference_id": saleID, "payment_type": "void_reversal"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// A voided card sale owes the customer money until a person refunds it on the
// terminal or gateway and marks it refunded with a reference; a recorded
// gateway charge id changes nothing.
func TestVoidCardSale_PendingUntilMarkedRefunded(t *testing.T) {
	for _, details := range []map[string]any{nil, {"gateway_transaction_id": "pi_123"}} {
		f := newRefundFixture(t, "s1", "card", details)
		f.void(t, "s1")
		rows := f.reversals(t, "s1")
		if len(rows) != 1 {
			t.Fatalf("reversals = %d", len(rows))
		}
		row := rows[0]
		if row["status"] != "pending" || row["refund_status"] != refundStatusPending || row["gateway_transaction_id"] != nil {
			t.Fatalf("card reversal = %v", row)
		}

		list, err := f.svc.ListPendingRefunds(f.ctx, ListPendingRefundsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if list.Total != 1 || len(list.Items) != 1 {
			t.Fatalf("pending refunds = %+v", list)
		}
		item := list.Items[0]
		if item.SaleID != "s1" || item.SaleNumber != "INV-s1" || item.Amount != 50 || item.PaymentMethod != "card" ||
			item.RefundStatus != refundStatusPending || item.Source != "void" {
			t.Fatalf("pending refund item = %+v", item)
		}

		if _, err := f.svc.MarkPendingRefundManual(f.ctx, PendingRefundActionRequest{PaymentID: item.PaymentID}); !isValidationErr(err) {
			t.Fatalf("mark refunded without a reference = %v, want validation", err)
		}
		out, err := f.svc.MarkPendingRefundManual(f.ctx, PendingRefundActionRequest{PaymentID: item.PaymentID, Reference: "RCPT-77", Note: "terminal"})
		if err != nil {
			t.Fatal(err)
		}
		if out["status"] != "completed" || out["refund_status"] != refundStatusManual || out["void_reason"] == nil {
			t.Fatalf("after manual: %v", out)
		}
		again, err := f.svc.MarkPendingRefundManual(f.ctx, PendingRefundActionRequest{PaymentID: item.PaymentID, Reference: "other"})
		if err != nil || again["void_reason"] != out["void_reason"] {
			t.Fatalf("second manual mark must be a no-op: %v, %v", again["void_reason"], err)
		}
		list, err = f.svc.ListPendingRefunds(f.ctx, ListPendingRefundsRequest{})
		if err != nil || list.Total != 0 {
			t.Fatalf("pending after manual = %+v, %v", list, err)
		}
	}
}

func TestVoidCashSale_NoRefundRecord(t *testing.T) {
	f := newRefundFixture(t, "s1", "cash", nil)
	f.void(t, "s1")
	row := f.reversals(t, "s1")[0]
	if row["status"] != "completed" || row["refund_status"] != nil {
		t.Fatalf("cash reversal: %v %v", row["status"], row["refund_status"])
	}
}

func TestMarkPendingRefundManual_UnknownPayment(t *testing.T) {
	f := newRefundFixture(t, "s1", "card", nil)
	_, err := f.svc.MarkPendingRefundManual(f.ctx, PendingRefundActionRequest{PaymentID: "nope", Reference: "r"})
	if !apperr.IsNotFound(err) {
		t.Fatalf("err = %v", err)
	}
}

// seedSaleTenders records the checkout Payment rows a void reverses: one per
// split tender, or one for the whole total.
func seedSaleTenders(repo *testutil.MockEntityRepository, saleID, method string, total float64, paymentDetails map[string]any) {
	type split struct {
		method string
		amount float64
	}
	var splits []split
	if items, ok := paymentDetails["split_payments"].([]any); ok {
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				amount, _ := m["amount"].(float64)
				splits = append(splits, split{method: fmt.Sprint(m["method"]), amount: amount})
			}
		}
	}
	if len(splits) == 0 {
		splits = []split{{method: method, amount: total}}
	}
	for i, sp := range splits {
		repo.Seed("Payment", map[string]any{
			"id": fmt.Sprintf("%s-pay-%d", saleID, i), "tenant_id": "t1", "company_id": "c1",
			"reference_type": "sale", "reference_id": saleID, "payment_type": "sale_payment",
			"payment_method": sp.method, "amount": sp.amount, "status": "completed",
		})
	}
}
