package receiving

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

// orderBillsStore is stubStore with an order's receipts and their draft
// bills; it keeps the approval batch each bill was issued in.
type orderBillsStore struct {
	*stubStore
	receiptIDs []string
	bills      map[string]receiptBillDoc // by receipt
	batches    map[string]*approvalchain.Batch
}

func (s *orderBillsStore) OrderReceiptIDs(context.Context, receiptScope, string) ([]string, error) {
	return s.receiptIDs, nil
}

func (s *orderBillsStore) ReceiptBill(_ context.Context, _ receiptScope, receiptID string) (receiptBillDoc, bool, error) {
	bill, ok := s.bills[receiptID]
	return bill, ok, nil
}

func (s *orderBillsStore) UpdateBill(ctx context.Context, billID string, _ map[string]any) (map[string]any, error) {
	s.batches[billID] = nil
	if batch, _, ok := approvalchain.BatchOf(ctx, approvalchain.RecordSupplierBill, billID); ok {
		s.batches[billID] = &batch
	}
	return map[string]any{"id": billID, "status": "sent"}, nil
}

func newOrderBillsFixture(bills ...receiptBillDoc) (*receivingFixture, *orderBillsStore) {
	f := newReceivingFixture("received")
	f.store.po.Currency = "EUR"
	f.fin.rate = 2
	store := &orderBillsStore{stubStore: f.store, bills: map[string]receiptBillDoc{}, batches: map[string]*approvalchain.Batch{}}
	for i, bill := range bills {
		receiptID := "r-" + strconv.Itoa(i+1)
		store.receiptIDs = append(store.receiptIDs, receiptID)
		store.bills[receiptID] = bill
	}
	f.port.receipts = store
	return f, store
}

// seedBillChain gives the company a supplier bill approval chain.
func seedBillChain(f *receivingFixture) {
	f.repo.Seed(approvalchain.Entity, map[string]any{
		"id": "chain-bill-1", "tenant_id": "t1", "company_id": "c1",
		"name": "Bill sign-off", "record_type": approvalchain.RecordSupplierBill, "min_amount": 10000.0, "is_active": true,
		"stages": []map[string]any{{"name": "Manager", "approver": map[string]any{"type": "role", "role": "manager"}, "required_approvals": 1}},
	})
}

// The order's bills issued as the supplier's one invoice go to approval as a
// whole: each is matched on their combined total in the company's base
// currency (USD), each bill at its own rate when it has one, else at today's.
func TestBillPurchaseOrderMatchesTheInvoiceTotal(t *testing.T) {
	f, store := newOrderBillsFixture(
		receiptBillDoc{ID: "bill-r1", Status: "draft", Currency: "EUR", Total: 6000},
		receiptBillDoc{ID: "bill-r2", Status: "draft", Currency: "EUR", Total: 6000, ExchangeRate: 1.5},
	)
	seedBillChain(f)
	if _, err := f.port.BillPurchaseOrder(f.ctx, receivingtypes.BillPurchaseOrderRequest{
		PurchaseOrderID: "po-1", SupplierInvoiceRef: "INV-77", Total: 12000,
	}); err != nil {
		t.Fatal(err)
	}
	ids := []string{"bill-r1", "bill-r2"}
	for _, id := range ids {
		batch := store.batches[id]
		// 6,000 at today's 2, and 6,000 at the bill's own 1.5.
		if batch == nil || !slices.Equal(batch.RecordIDs, ids) || batch.Amount != 21000 {
			t.Fatalf("%s was issued in batch %+v, want both bills for USD 21,000", id, batch)
		}
	}
	if today := time.Now().UTC().Format(time.DateOnly); f.fin.fxDate.Format(time.DateOnly) != today {
		t.Fatalf("rate asked for %v, want today %s", f.fin.fxDate, today)
	}
}

// A single draft bill is the invoice: it is matched on its own total.
func TestBillPurchaseOrderSingleBillIsNotBatched(t *testing.T) {
	f, store := newOrderBillsFixture(receiptBillDoc{ID: "bill-r1", Status: "draft", Currency: "EUR", Total: 6000})
	if _, err := f.port.BillPurchaseOrder(f.ctx, receivingtypes.BillPurchaseOrderRequest{
		PurchaseOrderID: "po-1", SupplierInvoiceRef: "INV-77", Total: 6000,
	}); err != nil {
		t.Fatal(err)
	}
	if batch, issued := store.batches["bill-r1"]; !issued || batch != nil {
		t.Fatalf("single bill: issued %v in batch %+v, want issued alone", issued, batch)
	}
}

// Without a supplier bill chain, the bills are issued as before: no batch is
// formed and no exchange rate is looked up for one.
func TestBillPurchaseOrderWithoutAChainLooksUpNoRate(t *testing.T) {
	f, store := newOrderBillsFixture(
		receiptBillDoc{ID: "bill-r1", Status: "draft", Currency: "EUR", Total: 6000},
		receiptBillDoc{ID: "bill-r2", Status: "draft", Currency: "EUR", Total: 6000},
	)
	if _, err := f.port.BillPurchaseOrder(f.ctx, receivingtypes.BillPurchaseOrderRequest{
		PurchaseOrderID: "po-1", SupplierInvoiceRef: "INV-77", Total: 12000,
	}); err != nil {
		t.Fatal(err)
	}
	for id, batch := range store.batches {
		if batch != nil {
			t.Fatalf("%s was issued in batch %+v with no chain", id, batch)
		}
	}
	if !f.fin.fxDate.IsZero() {
		t.Fatalf("rate looked up for %v with no chain", f.fin.fxDate)
	}
}
