package receiving

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	receivingservice "github.com/LinearBits/linear-erp/internal/modules/receiving/service"
	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubInventoryPort struct {
	items            []plugincaps.StockItem
	calls            int
	valuationChanges map[string]float64
}

func (s *stubInventoryPort) AtomicStockUpdate(_ context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	s.calls++
	s.items = append(s.items, req.Items...)
	values := make(map[string]float64, len(req.Items))
	for _, item := range req.Items {
		values[item.ProductID] += item.Delta * item.UnitCost
	}
	if s.valuationChanges != nil {
		values = s.valuationChanges
	}
	return plugincaps.StockUpdateResult{ValuationChanges: values}, nil
}

type recordingFinance struct {
	plugincaps.FinancePostPort
	entries []plugincaps.JournalEntryRequest
	rate    float64
	fxDate  time.Time
}

func (r *recordingFinance) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	r.entries = append(r.entries, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-1"}, nil
}

func (r *recordingFinance) BaseCurrencyRate(_ context.Context, req plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	r.fxDate = req.Date
	if r.rate > 0 {
		return plugincaps.BaseCurrencyRate{Rate: r.rate, Foreign: true}, nil
	}
	return plugincaps.BaseCurrencyRate{Rate: 1}, nil
}

// stubStore keeps one purchase order and the receipts in memory.
type stubStore struct {
	po           purchaseOrderHead
	lines        []orderLine
	receipts     map[string]string // id → status
	receiptHeads map[string]receiptHead
	marked       map[string][]receiptLine
	quick        quickReceipt
	tracking     map[string]lineTracking // by product
	serials      map[string]bool
	bills        []draftBill
	badWarehouse bool
	// defaultWarehouse is the company's oldest active warehouse.
	defaultWarehouse string
}

func newStubStore(status string) *stubStore {
	return &stubStore{
		po: purchaseOrderHead{ID: "po-1", Status: status, SupplierID: "v-1", SupplierName: "Acme", OrderNumber: "PO-1"},
		lines: []orderLine{
			{ID: "l-1", ProductID: "p-1", Ordered: 10, UnitCost: 3},
			{ID: "l-2", ProductID: "p-2", Ordered: 4, UnitCost: 20, Description: "Kettle"},
			{ID: "l-3", ProductID: "p-1", Ordered: 5, UnitCost: 5},
		},
		receipts:     map[string]string{},
		receiptHeads: map[string]receiptHead{},
		marked:       map[string][]receiptLine{},
		tracking:     map[string]lineTracking{},
		serials:      map[string]bool{},
	}
}

func (s *stubStore) InTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func (s *stubStore) LockPurchaseOrder(_ context.Context, _ receiptScope, id string) (purchaseOrderHead, []orderLine, error) {
	if id != s.po.ID {
		return purchaseOrderHead{}, nil, apperr.NotFound("purchase order", id)
	}
	return s.po, append([]orderLine(nil), s.lines...), nil
}

func (s *stubStore) CheckWarehouse(context.Context, receiptScope, string) error {
	if s.badWarehouse {
		return apperr.Validation("warehouse was not found or is inactive")
	}
	return nil
}

func (s *stubStore) BeginReceipt(_ context.Context, _ receiptScope, head receiptHead) (bool, string, []receiptLine, error) {
	if _, ok := s.receipts[head.ID]; !ok {
		s.receipts[head.ID] = "draft"
		head.Number = fmt.Sprintf("GRN-%06d", len(s.receiptHeads)+1)
		s.receiptHeads[head.ID] = head
	}
	stored := s.receiptHeads[head.ID]
	if stored.PurchaseOrderID != head.PurchaseOrderID || stored.WarehouseID != head.WarehouseID || stored.SupplierID != head.SupplierID ||
		stored.Notes != head.Notes || (head.ReceivedDateExplicit && !stored.ReceivedAt.Equal(head.ReceivedAt)) {
		return false, "", nil, apperr.Conflict("receipt_id is already used by another receipt")
	}
	return s.receipts[head.ID] == "received", stored.Number, s.marked[head.ID], nil
}

func (s *stubStore) PostedReceipt(_ context.Context, _ receiptScope, receiptID, purchaseOrderID string) (postedReceiptSnapshot, bool, error) {
	head := s.receiptHeads[receiptID]
	if s.receipts[receiptID] != "received" || head.PurchaseOrderID != purchaseOrderID {
		return postedReceiptSnapshot{}, false, nil
	}
	return postedReceiptSnapshot{WarehouseID: head.WarehouseID, SupplierName: head.SupplierName, Currency: head.Currency}, true, nil
}

func (s *stubStore) PostedReceiptBillID(_ context.Context, _ receiptScope, receiptID string) (string, error) {
	for _, bill := range s.bills {
		if bill.ReceiptID == receiptID {
			return bill.ID, nil
		}
	}
	return "", nil
}

func (s *stubStore) PurchaseBillHistory(context.Context, receiptScope, string, int) (map[string]receiptBillHistory, error) {
	return nil, nil
}

func (s *stubStore) ApplyPurchaseOrderReceipt(_ context.Context, _ receiptScope, _ string, received map[string]float64, _ float64) (string, error) {
	open := false
	for i := range s.lines {
		s.lines[i].Received += received[s.lines[i].ID]
		if s.lines[i].Received < s.lines[i].Ordered {
			open = true
		}
	}
	s.po.Status = "received"
	if open {
		s.po.Status = "partially_received"
	}
	return s.po.Status, nil
}

func (s *stubStore) MarkReceived(_ context.Context, _ receiptScope, id string, lines []receiptLine) error {
	s.receipts[id] = "received"
	s.marked[id] = lines
	return nil
}

func (s *stubStore) SaveReceiptPolicy(_ context.Context, _ receiptScope, _ string, _ map[string]any) error {
	return nil
}

func (s *stubStore) ProductTracking(_ context.Context, _ receiptScope, keys []productKey) (map[productKey]lineTracking, error) {
	out := map[productKey]lineTracking{}
	for _, k := range keys {
		out[k] = s.tracking[k.ProductID]
	}
	return out, nil
}

func (s *stubStore) ExistingSerials(_ context.Context, _ receiptScope, serials []string) ([]string, error) {
	var taken []string
	for _, sn := range serials {
		if s.serials[sn] {
			taken = append(taken, sn)
		}
	}
	return taken, nil
}

func (s *stubStore) RecordTracking(_ context.Context, _ receiptScope, _ receiptHead, lines []receiptLine) error {
	for _, l := range lines {
		for _, sn := range l.SerialNumbers {
			s.serials[sn] = true
		}
	}
	return nil
}

func (s *stubStore) PrepareQuickReceipt(ctx context.Context, _ receiptScope, req receivingtypes.QuickReceiveRequest, at time.Time, defaultWarehouse func(context.Context) (string, error)) (quickReceipt, error) {
	out := s.quick
	if out.WarehouseID == "" && req.WarehouseID == "" && req.RegisterID == "" && defaultWarehouse != nil {
		id, err := defaultWarehouse(ctx)
		if err != nil {
			return out, err
		}
		out.WarehouseID = id
	}
	out.ID, out.SupplierID, out.ReceivedAt = req.ReceiptID, req.SupplierID, at
	out.ReceivedDateExplicit = strings.TrimSpace(req.ReceivedDate) != ""
	out.Notes = strings.TrimSpace(req.Notes)
	if ref := strings.TrimSpace(req.Reference); ref != "" {
		out.Notes = strings.TrimSpace("Supplier reference: " + ref + "\n" + out.Notes)
	}
	if out.WarehouseID == "" {
		out.WarehouseID = req.WarehouseID
	}
	return out, nil
}

func (s *stubStore) DefaultWarehouseID(context.Context, receiptScope) (string, error) {
	return s.defaultWarehouse, nil
}

func (s *stubStore) CreateDraftBill(_ context.Context, _ receiptScope, bill draftBill) error {
	s.bills = append(s.bills, bill)
	return nil
}

// Returns run against Postgres (receiving_flow_integration_test); the unit
// stub refuses them.
func (s *stubStore) ReceiptOrderID(context.Context, receiptScope, string) (string, error) {
	return "", errors.New("returns are not stubbed")
}

func (s *stubStore) LockReceipt(context.Context, receiptScope, string) (lockedReceipt, error) {
	return lockedReceipt{}, errors.New("returns are not stubbed")
}

func (s *stubStore) RecordReturn(context.Context, receiptScope, string, []receiptLine, supplierReturn) error {
	return errors.New("returns are not stubbed")
}

func (s *stubStore) ReturnReceipt(context.Context, receiptScope, string, string) (string, error) {
	return "", errors.New("returns are not stubbed")
}

func (s *stubStore) ReturnPurchaseOrderReceipt(context.Context, receiptScope, string, map[string]float64) (string, error) {
	return "", errors.New("returns are not stubbed")
}

func (s *stubStore) ReceiptBill(context.Context, receiptScope, string) (receiptBillDoc, bool, error) {
	return receiptBillDoc{}, false, nil
}

func (s *stubStore) UpdateDraftBillItems(context.Context, string, []map[string]any) error {
	return errors.New("returns are not stubbed")
}

func (s *stubStore) CreateSupplierCreditNote(context.Context, receiptScope, supplierCreditNote) error {
	return errors.New("returns are not stubbed")
}

func (s *stubStore) OrderReceiptIDs(context.Context, receiptScope, string) ([]string, error) {
	return nil, errors.New("order bills are not stubbed")
}

func (s *stubStore) UpdateBill(context.Context, string, map[string]any) (map[string]any, error) {
	return nil, errors.New("order bills are not stubbed")
}

type receivingFixture struct {
	store *stubStore
	inv   *stubInventoryPort
	fin   *recordingFinance
	port  *receiver
	ctx   context.Context
	repo  *testutil.MockEntityRepository
}

func newReceivingFixture(status string) *receivingFixture {
	reg := pluginkit.NewServiceRegistry()
	f := &receivingFixture{store: newStubStore(status), inv: &stubInventoryPort{}, fin: &recordingFinance{}}
	reg.Register(plugincaps.CapInventoryStock, plugincaps.InventoryPort(f.inv))
	reg.Register(plugincaps.CapFinancePost, plugincaps.FinancePostPort(f.fin))
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	f.repo = repo
	f.port = newReceiver(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg}), f.store)
	f.ctx = tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	return f
}

func poReceipt(lines ...receivingtypes.ReceivePurchaseOrderLine) receivingtypes.ReceivePurchaseOrderRequest {
	return receivingtypes.ReceivePurchaseOrderRequest{PurchaseOrderID: "po-1", ReceiptID: "r-1", WarehouseID: "wh-1", Lines: lines}
}

func journalTotals(t *testing.T, entry plugincaps.JournalEntryRequest) (debit, credit float64) {
	t.Helper()
	for _, l := range entry.Lines {
		debit += l.Debit
		credit += l.Credit
	}
	return debit, credit
}

func TestReceiptLinesMatchAllowsSpecificLineToDisplaceWildcard(t *testing.T) {
	stored := []receiptLine{
		{PurchaseOrderLineID: "a", ProductID: "p"},
		{PurchaseOrderLineID: "b", ProductID: "p"},
	}
	if !receiptLinesMatch(2, stored, func(i int, line receiptLine) bool {
		if i == 0 {
			return line.ProductID == "p"
		}
		return line.PurchaseOrderLineID == "a"
	}) {
		t.Fatal("a product-only line should match the remaining order line")
	}
}

func TestReceivePurchaseOrderReplayNormalizesOptionalLineIdentity(t *testing.T) {
	f := newReceivingFixture("approved")
	req := poReceipt(receivingtypes.ReceivePurchaseOrderLine{
		PurchaseOrderLineID: " ", ProductID: " p-2 ", VariantID: " ", Quantity: 1,
	})
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err != nil {
		t.Fatal(err)
	}
	again, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil || !again.AlreadyReceived || f.inv.calls != 1 {
		t.Fatalf("identical normalized retry = %+v, err=%v, stock calls=%d", again, err, f.inv.calls)
	}
}

func TestReceivePurchaseOrderStoresQuantityAtStockPrecision(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ordered float64
		amounts []float64
	}{
		{name: "combined lines", ordered: 0.3, amounts: []float64{0.1, 0.2}},
		{name: "float noise", ordered: 1, amounts: []float64{1.0000000001}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReceivingFixture("approved")
			f.store.lines[0].Ordered = tc.ordered
			lines := make([]receivingtypes.ReceivePurchaseOrderLine, len(tc.amounts))
			for i, amount := range tc.amounts {
				lines[i] = receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: amount}
			}
			req := poReceipt(lines...)
			if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err != nil {
				t.Fatalf("receive: %v", err)
			}
			if got := f.store.lines[0].Received; got != tc.ordered {
				t.Fatalf("received quantity = %v, want %v", got, tc.ordered)
			}
			if again, err := f.port.ReceivePurchaseOrder(f.ctx, req); err != nil || !again.AlreadyReceived || f.inv.calls != 1 {
				t.Fatalf("identical retry = %+v, err=%v, stock calls=%d", again, err, f.inv.calls)
			}
		})
	}
}

// A partial receipt posts its stock at the order's net line costs into the
// chosen warehouse, accrues goods received not invoiced, and leaves the order
// partially received; a retry posts nothing twice.
func TestReceivePurchaseOrder_PartialThenFullAndIdempotent(t *testing.T) {
	f := newReceivingFixture("sent")
	first := poReceipt(
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 4},
		receivingtypes.ReceivePurchaseOrderLine{ProductID: "p-2", Quantity: 1},
	)
	out, err := f.port.ReceivePurchaseOrder(f.ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if out.PurchaseOrderStatus != "partially_received" || out.Total != 32 || out.AlreadyReceived || out.ReceiptNumber != "GRN-000001" {
		t.Fatalf("result = %+v", out)
	}
	if len(f.inv.items) != 2 || f.inv.items[0].WarehouseID != "wh-1" || f.inv.items[0].UnitCost != 3 || f.inv.items[0].ReferenceID != "r-1" || f.inv.items[0].ReferenceNumber != "GRN-000001" {
		t.Fatalf("stock = %+v", f.inv.items)
	}
	if len(f.fin.entries) != 1 || f.fin.entries[0].DedupeKey != plugincaps.GoodsReceiptJournalKey("r-1") {
		t.Fatalf("journals = %+v", f.fin.entries)
	}
	if d, c := journalTotals(t, f.fin.entries[0]); d != 32 || c != 32 {
		t.Fatalf("journal = Dr %v / Cr %v, want 32", d, c)
	}
	if got := f.store.marked["r-1"]; len(got) != 2 || got[1].PurchaseOrderLineID != "l-2" || got[1].ProductName != "Kettle" {
		t.Fatalf("receipt lines = %+v", got)
	}

	changed := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 4})
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed lines replay err = %v, want conflict", err)
	}
	changed = first
	changed.Lines = append([]receivingtypes.ReceivePurchaseOrderLine(nil), first.Lines...)
	changed.Lines[0].PurchaseOrderLineID = ""
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("unidentified line replay err = %v, want conflict", err)
	}
	changed = first
	changed.WarehouseID = "wh-other"
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed warehouse replay err = %v, want conflict", err)
	}
	again, err := f.port.ReceivePurchaseOrder(f.ctx, first)
	if err != nil || !again.AlreadyReceived || again.Total != out.Total || f.inv.calls != 1 || len(f.fin.entries) != 1 {
		t.Fatalf("retry = %+v %v (stock calls %d, journals %d)", again, err, f.inv.calls, len(f.fin.entries))
	}
	reordered := first
	reordered.Lines = []receivingtypes.ReceivePurchaseOrderLine{first.Lines[1], first.Lines[0]}
	again, err = f.port.ReceivePurchaseOrder(f.ctx, reordered)
	if err != nil || !again.AlreadyReceived || f.inv.calls != 1 || len(f.fin.entries) != 1 {
		t.Fatalf("reordered retry = %+v %v (stock calls %d, journals %d)", again, err, f.inv.calls, len(f.fin.entries))
	}

	rest := poReceipt(
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 6},
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-2", Quantity: 3},
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-3", Quantity: 5},
	)
	rest.ReceiptID = "r-2"
	out, err = f.port.ReceivePurchaseOrder(f.ctx, rest)
	if err != nil || out.PurchaseOrderStatus != "received" {
		t.Fatalf("second receipt = %+v %v", out, err)
	}
	// Two lines of p-1 in one receipt are one stock movement at the weighted cost.
	merged := f.inv.items[2]
	if len(f.inv.items) != 4 || merged.ProductID != "p-1" || merged.Delta != 11 || merged.UnitCost != 3.9091 {
		t.Fatalf("stock = %+v", f.inv.items)
	}
}

func TestReceivePurchaseOrderRejectsInvalidStoredReplayTotal(t *testing.T) {
	f := newReceivingFixture("sent")
	req := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1})
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err != nil {
		t.Fatal(err)
	}
	f.store.marked[req.ReceiptID][0].UnitCost = math.Inf(1)
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err == nil {
		t.Fatal("replayed a receipt with an invalid stored total")
	}
	if f.inv.calls != 1 || len(f.fin.entries) != 1 {
		t.Fatalf("replay posted again: stock calls %d, journals %d", f.inv.calls, len(f.fin.entries))
	}
}

func TestReceivePurchaseOrderRoundsLineSubtotals(t *testing.T) {
	f := newReceivingFixture("sent")
	f.store.lines[0].UnitCost = 0.005
	f.store.lines[1].UnitCost = 0.005
	req := poReceipt(
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1},
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-2", Quantity: 1},
	)
	out, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil || out.Total != 0.02 {
		t.Fatalf("receipt total = %v, err = %v; want 0.02", out.Total, err)
	}
	if debit, credit := journalTotals(t, f.fin.entries[0]); debit != 0.02 || credit != 0.02 {
		t.Fatalf("journal = %v / %v; want 0.02", debit, credit)
	}
	again, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil || !again.AlreadyReceived || again.Total != out.Total {
		t.Fatalf("retry = %+v, err = %v", again, err)
	}
}

func TestResolvePurchaseOrderLinesRequiresIDForRepeatedProduct(t *testing.T) {
	lines := newStubStore("sent").lines
	if _, err := resolvePurchaseOrderLines([]receivingtypes.ReceivePurchaseOrderLine{{ProductID: "p-1", Quantity: 1}}, lines, "wh-1", 0); err == nil {
		t.Fatal("ambiguous product-only receipt was accepted")
	}
	got, err := resolvePurchaseOrderLines([]receivingtypes.ReceivePurchaseOrderLine{{ProductID: "p-1", PurchaseOrderLineID: "l-3", Quantity: 1}}, lines, "wh-1", 0)
	if err != nil || len(got) != 1 || got[0].UnitCost != 5 {
		t.Fatalf("explicit order line = %+v, err = %v", got, err)
	}
	got, err = resolvePurchaseOrderLines([]receivingtypes.ReceivePurchaseOrderLine{{ProductID: "p-2", Quantity: 1}}, lines, "wh-1", 0)
	if err != nil || len(got) != 1 || got[0].PurchaseOrderLineID != "l-2" {
		t.Fatalf("unique product-only line = %+v, err = %v", got, err)
	}
}

func TestReceivePurchaseOrder_Refusals(t *testing.T) {
	cases := []struct {
		name   string
		status string
		mutate func(*receivingFixture, *receivingtypes.ReceivePurchaseOrderRequest)
		want   string
	}{
		{"over-receipt", "approved", func(_ *receivingFixture, r *receivingtypes.ReceivePurchaseOrderRequest) {
			r.Lines = []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l-2", Quantity: 5}}
		}, "exceeds the 4 still open"},
		{"over-receipt across two lines of one po line", "approved", func(_ *receivingFixture, r *receivingtypes.ReceivePurchaseOrderRequest) {
			r.Lines = []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l-2", Quantity: 3}, {PurchaseOrderLineID: "l-2", Quantity: 2}}
		}, "still open"},
		{"draft order", "draft", nil, "only approved or sent orders can be received"},
		{"submitted order", "submitted", nil, "only approved or sent orders can be received"},
		{"received order", "received", nil, "already fully received"},
		{"no warehouse", "approved", func(_ *receivingFixture, r *receivingtypes.ReceivePurchaseOrderRequest) { r.WarehouseID = "" }, "choose the warehouse"},
		{"foreign warehouse", "approved", func(f *receivingFixture, _ *receivingtypes.ReceivePurchaseOrderRequest) { f.store.badWarehouse = true }, "not found or is inactive"},
		{"unknown line", "approved", func(_ *receivingFixture, r *receivingtypes.ReceivePurchaseOrderRequest) {
			r.Lines = []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l-9", Quantity: 1}}
		}, "is not a line of this purchase order"},
		{"product not ordered", "approved", func(_ *receivingFixture, r *receivingtypes.ReceivePurchaseOrderRequest) {
			r.Lines = []receivingtypes.ReceivePurchaseOrderLine{{ProductID: "p-9", Quantity: 1}}
		}, "no open line for product p-9"},
		{"zero quantity", "approved", func(_ *receivingFixture, r *receivingtypes.ReceivePurchaseOrderRequest) {
			r.Lines = []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l-1", Quantity: 0}}
		}, "greater than zero"},
		{"quantity below stock precision", "approved", func(_ *receivingFixture, r *receivingtypes.ReceivePurchaseOrderRequest) {
			r.Lines = []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l-1", Quantity: 0.00001}}
		}, "at most four decimal places"},
		{"receipt id of another order", "approved", func(f *receivingFixture, _ *receivingtypes.ReceivePurchaseOrderRequest) {
			f.store.receipts["r-1"] = "received"
			f.store.receiptHeads["r-1"] = receiptHead{PurchaseOrderID: "po-other", WarehouseID: "wh-1", SupplierID: "v-1"}
		}, "already used by another receipt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newReceivingFixture(tc.status)
			req := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1})
			if tc.mutate != nil {
				tc.mutate(f, &req)
			}
			_, err := f.port.ReceivePurchaseOrder(f.ctx, req)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if f.inv.calls != 0 || len(f.fin.entries) != 0 {
				t.Fatal("a refused receipt must post nothing")
			}
		})
	}
	t.Run("no company scope", func(t *testing.T) {
		f := newReceivingFixture("approved")
		if _, err := f.port.ReceivePurchaseOrder(context.Background(), poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1})); !apperr.IsForbidden(err) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestReceivePurchaseOrder_AcceptsFourDecimalQuantity(t *testing.T) {
	f := newReceivingFixture("approved")
	_, err := f.port.ReceivePurchaseOrder(f.ctx, poReceipt(receivingtypes.ReceivePurchaseOrderLine{
		PurchaseOrderLineID: "l-1", Quantity: 0.0001,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if f.inv.calls != 1 {
		t.Fatalf("stock updates=%d, want 1", f.inv.calls)
	}
}

// A foreign-currency order is stocked and accrued in base currency.
func TestReceivePurchaseOrder_ForeignOrderInBaseCurrency(t *testing.T) {
	f := newReceivingFixture("approved")
	f.store.po.Currency = "USD"
	f.fin.rate = 50
	req := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-2", Quantity: 2})
	req.ReceivedDate = "2024-01-15"
	out, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if out.Total != 40 || f.inv.items[0].UnitCost != 1000 {
		t.Fatalf("total %v (order currency), stock cost %v (base)", out.Total, f.inv.items[0].UnitCost)
	}
	if want := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC); !f.fin.fxDate.Equal(want) {
		t.Fatalf("fx date = %v, want receipt date 2024-01-15 UTC", f.fin.fxDate)
	}
	if !f.fin.entries[0].Date.Equal(time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("journal date = %v, want 2024-01-15", f.fin.entries[0].Date)
	}
	if d, _ := journalTotals(t, f.fin.entries[0]); d != 2000 {
		t.Fatalf("journal debit = %v, want 2000", d)
	}
	if f.store.marked["r-1"][0].UnitCost != 20 {
		t.Fatal("the receipt keeps the order-currency cost")
	}
	if f.store.receiptHeads["r-1"].Currency != "USD" {
		t.Fatalf("receipt currency = %q, want the order's USD", f.store.receiptHeads["r-1"].Currency)
	}
	// Accounts payable gets the receipt's draft bill in the order's currency.
	if len(f.store.bills) != 1 || out.BillID != "bill-r-1" {
		t.Fatalf("bills = %+v, bill id %q", f.store.bills, out.BillID)
	}
	bill := f.store.bills[0]
	if bill.ID != "bill-r-1" || bill.ReceiptID != "r-1" || bill.Currency != "USD" || bill.Total != 40 ||
		bill.SupplierID != "v-1" || len(bill.Items) != 1 || bill.Items[0]["unit_price"] != 20.0 {
		t.Fatalf("draft bill = %+v", bill)
	}
}

// A receipt against an order without a currency is in the company currency.
func TestReceivePurchaseOrder_DefaultsToCompanyCurrency(t *testing.T) {
	f := newReceivingFixture("approved")
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1})); err != nil {
		t.Fatal(err)
	}
	if got := f.store.receiptHeads["r-1"].Currency; got != "USD" {
		t.Fatalf("receipt currency = %q, want the company's USD", got)
	}
	if len(f.store.bills) != 1 || f.store.bills[0].Currency != "USD" {
		t.Fatalf("bills = %+v", f.store.bills)
	}
}

func TestReceivePurchaseOrderRoundsConvertedStockCost(t *testing.T) {
	f := newReceivingFixture("approved")
	f.store.po.Currency = "USD"
	f.fin.rate = 1.234567
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-2", Quantity: 2})); err != nil {
		t.Fatal(err)
	}
	if cost := f.inv.items[0].UnitCost; cost != 24.6913 {
		t.Fatalf("converted stock cost = %v, want 24.6913", cost)
	}
}

func TestReceiptRejectsUnitCostBelowStockPrecision(t *testing.T) {
	f := newReceivingFixture("approved")
	err := f.port.postStockAndJournal(f.ctx, receiptScope{TenantID: "t1", CompanyID: "c1"}, "r-test", "GRN-r-test",
		[]receiptLine{{ProductID: "p-1", WarehouseID: "wh-1", Quantity: 1, UnitCost: 0.00001}}, "", time.Now())
	if !apperr.IsClientStatus(err) || f.inv.calls != 0 {
		t.Fatalf("unrepresentable receipt cost reached stock: err=%v, calls=%d", err, f.inv.calls)
	}
}

func TestReceiptBooksStockCostRoundingVariance(t *testing.T) {
	for _, tc := range []struct {
		name          string
		lines         []receiptLine
		wantInventory float64
		wantGRNI      float64
		wantPPVDebit  float64
		wantPPVCredit float64
	}{
		{"merged cost changes accounting total", []receiptLine{
			{ProductID: "p-1", WarehouseID: "wh-1", Quantity: 60000, UnitCost: 3},
			{ProductID: "p-1", WarehouseID: "wh-1", Quantity: 50000, UnitCost: 5},
		}, 430001, 430000, 0, 1},
		{"product valuation errors offset", []receiptLine{
			{ProductID: "p-1", WarehouseID: "wh-1", Quantity: 60000, UnitCost: 3},
			{ProductID: "p-1", WarehouseID: "wh-1", Quantity: 50000, UnitCost: 5},
			{ProductID: "p-2", WarehouseID: "wh-1", Quantity: 60000, UnitCost: 5},
			{ProductID: "p-2", WarehouseID: "wh-1", Quantity: 50000, UnitCost: 3},
		}, 880000, 880000, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReceivingFixture("approved")
			err := f.port.postStockAndJournal(f.ctx, receiptScope{TenantID: "t1", CompanyID: "c1"}, "r-test", "GRN-r-test", tc.lines, "", time.Now())
			if err != nil || f.inv.calls != 1 || len(f.fin.entries) != 1 {
				t.Fatalf("receipt = %v, stock calls = %d, journals = %d", err, f.inv.calls, len(f.fin.entries))
			}
			var inventory, grni, ppvDebit, ppvCredit float64
			for _, line := range f.fin.entries[0].Lines {
				switch line.AccountID {
				case plugincaps.InventoryAccount:
					inventory += line.Debit - line.Credit
				case plugincaps.GoodsReceivedNotInvoicedAccount:
					grni += line.Credit - line.Debit
				case plugincaps.PurchasePriceVarianceAccount:
					ppvDebit += line.Debit
					ppvCredit += line.Credit
				}
			}
			if inventory != tc.wantInventory || grni != tc.wantGRNI || ppvDebit != tc.wantPPVDebit || ppvCredit != tc.wantPPVCredit {
				t.Fatalf("journal inventory=%v grni=%v ppv debit=%v credit=%v", inventory, grni, ppvDebit, ppvCredit)
			}
		})
	}
}

func TestReceiptKeepsDistinctVariantAndWarehouseKeys(t *testing.T) {
	f := newReceivingFixture("approved")
	lines := []receiptLine{
		{ProductID: "p", VariantID: "a|b", WarehouseID: "c", Quantity: 1, UnitCost: 3},
		{ProductID: "p", VariantID: "a", WarehouseID: "b|c", Quantity: 1, UnitCost: 3},
	}
	if err := f.port.postStockAndJournal(f.ctx, receiptScope{TenantID: "t1", CompanyID: "c1"}, "r-keys", "GRN-r-keys", lines, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(f.inv.items) != 2 || f.inv.items[0].VariantID != "a|b" || f.inv.items[0].WarehouseID != "c" ||
		f.inv.items[1].VariantID != "a" || f.inv.items[1].WarehouseID != "b|c" {
		t.Fatalf("distinct stock destinations were merged: %+v", f.inv.items)
	}
	// The movement list is searched by document number: the receipt's goes with its stock.
	if f.inv.items[0].ReferenceID != "r-keys" || f.inv.items[0].ReferenceNumber != "GRN-r-keys" {
		t.Fatalf("stock movement reference = %q / %q, want the receipt id and number", f.inv.items[0].ReferenceID, f.inv.items[0].ReferenceNumber)
	}
}

// Quick receive posts, in one transaction, the goods receipt's stock at the
// line costs, its journal and a draft supplier bill; a retry receives nothing.
func TestQuickReceive_ReceivesStockPostsJournalAndDraftsBill(t *testing.T) {
	f := newReceivingFixture("approved")
	f.store.quick = quickReceipt{receiptHead: receiptHead{WarehouseID: "wh-reg", SupplierName: "Acme", Currency: "EGP"}}
	req := receivingtypes.QuickReceiveRequest{
		ReceiptID: "q-1", SupplierID: "v-1", RegisterID: "reg-1", Reference: "DN-7", ReceivedDate: "2026-09-20",
		Lines: []receivingtypes.QuickReceiveLine{
			{ProductID: "p1", Quantity: 3, UnitCost: 2.5, ProductName: "Tea"},
			{ProductID: "p2", Quantity: 1, UnitCost: 10},
		},
	}
	out, err := f.port.QuickReceive(f.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if out.BillID != "bill-q-1" || out.Total != 17.5 || out.ReceiptNumber != "GRN-000001" {
		t.Fatalf("result = %+v", out)
	}
	if len(f.inv.items) != 2 || f.inv.items[0].WarehouseID != "wh-reg" || f.inv.items[0].UnitCost != 2.5 {
		t.Fatalf("stock = %+v", f.inv.items)
	}
	if d, c := journalTotals(t, f.fin.entries[0]); d != 17.5 || c != 17.5 {
		t.Fatalf("journal = %v/%v", d, c)
	}
	if len(f.store.bills) != 1 || f.store.bills[0].Total != 17.5 || f.store.bills[0].SupplierRef != "DN-7" {
		t.Fatalf("bills = %+v", f.store.bills)
	}
	again, err := f.port.QuickReceive(f.ctx, req)
	if err != nil || !again.AlreadyReceived || f.inv.calls != 1 || len(f.store.bills) != 1 {
		t.Fatalf("retry = %+v %v", again, err)
	}
	reordered := req
	reordered.Lines = []receivingtypes.QuickReceiveLine{req.Lines[1], req.Lines[0]}
	again, err = f.port.QuickReceive(f.ctx, reordered)
	if err != nil || !again.AlreadyReceived || f.inv.calls != 1 || len(f.store.bills) != 1 {
		t.Fatalf("reordered retry = %+v %v", again, err)
	}
	changed := req
	changed.Lines = append([]receivingtypes.QuickReceiveLine(nil), req.Lines...)
	changed.Lines[0].UnitCost = 3
	if _, err := f.port.QuickReceive(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed quick receipt replay err = %v, want conflict", err)
	}
	changed = req
	changed.Reference = "DN-8"
	if _, err := f.port.QuickReceive(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed reference replay err = %v, want conflict", err)
	}
	changed = req
	changed.ReceivedDate = "2026-09-21"
	if _, err := f.port.QuickReceive(f.ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed date replay err = %v, want conflict", err)
	}
	f.store.quick.Currency = "JPY"
	f.store.quick.PostedTotal = &out.Total
	again, err = f.port.QuickReceive(f.ctx, req)
	if err != nil || !again.AlreadyReceived || again.Total != out.Total {
		t.Fatalf("replay after currency change = %+v %v, want stored total %v", again, err, out.Total)
	}
}

type postedQuickReceiptPool struct {
	db.Pool
	queries []string
}

func (p *postedQuickReceiptPool) QueryRow(_ context.Context, query string, _ ...any) pgx.Row {
	p.queries = append(p.queries, query)
	return postedQuickReceiptRow{}
}

type postedQuickReceiptRow struct{}

func (postedQuickReceiptRow) Scan(dest ...any) error {
	if len(dest) != 4 {
		return pgx.ErrNoRows
	}
	*dest[0].(*string) = "wh-original"
	*dest[1].(*string) = "Original supplier"
	*dest[2].(*string) = "USD"
	*dest[3].(*sql.NullFloat64) = sql.NullFloat64{Float64: 17.5, Valid: true}
	return nil
}

func TestPrepareQuickReceiptReplaysBeforeMutableLookups(t *testing.T) {
	pool := &postedQuickReceiptPool{}
	store := &postgresGoodsReceiptStore{pool: pool}
	head, err := store.PrepareQuickReceipt(context.Background(), receiptScope{TenantID: "t1", CompanyID: "c1"},
		receivingtypes.QuickReceiveRequest{ReceiptID: "q-1", SupplierID: "v-1", RegisterID: "reg-1"}, time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if head.WarehouseID != "wh-original" || head.SupplierName != "Original supplier" || head.Currency != "USD" ||
		head.PostedTotal == nil || *head.PostedTotal != 17.5 {
		t.Fatalf("posted receipt = %+v", head)
	}
	if len(pool.queries) != 1 || !strings.Contains(pool.queries[0], "FROM goods_receipts") ||
		!strings.Contains(pool.queries[0], "COALESCE(purchase_order_id, '') = $4") {
		t.Fatalf("replay queried mutable supplier or warehouse state: %v", pool.queries)
	}
}

func TestPurchaseOrderReceiptReplayKeepsWarehouseAndCurrency(t *testing.T) {
	f := newReceivingFixture("approved")
	f.store.defaultWarehouse = "wh-original"
	f.store.po.Currency = "USD"
	f.store.lines[0].UnitCost = 3.25
	req := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1})
	req.WarehouseID = ""

	first, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil || first.Total != 3.25 {
		t.Fatalf("initial receipt = %+v, err %v", first, err)
	}
	f.store.defaultWarehouse = "wh-reassigned"
	f.store.po.Currency = "JPY"
	replay, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil || !replay.AlreadyReceived || replay.Total != first.Total || f.inv.calls != 1 {
		t.Fatalf("receipt replay = %+v, err %v, stock posts %d", replay, err, f.inv.calls)
	}
}

func TestQuickReceive_Validation(t *testing.T) {
	f := newReceivingFixture("approved")
	for _, req := range []receivingtypes.QuickReceiveRequest{
		{SupplierID: "v", Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p", Quantity: 1}}},
		{ReceiptID: "r", Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p", Quantity: 1}}},
		{ReceiptID: "r", SupplierID: "v"},
		{ReceiptID: "r", SupplierID: "v", Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p", Quantity: -1}}},
		{ReceiptID: "r", SupplierID: "v", Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p", Quantity: 1.00001}}},
		{ReceiptID: "r", SupplierID: "v", ReceivedDate: "20/09/2026", Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p", Quantity: 1}}},
	} {
		if _, err := f.port.QuickReceive(f.ctx, req); err == nil {
			t.Fatalf("expected a validation error for %+v", req)
		}
	}
}

func TestQuickReceiveRejectsUnstorableUnitCost(t *testing.T) {
	f := newReceivingFixture("approved")
	req := receivingtypes.QuickReceiveRequest{
		ReceiptID: "q-precision", SupplierID: "v-1", WarehouseID: "wh-1",
		Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p-1", Quantity: 1000, UnitCost: 0.00001}},
	}
	if _, err := f.port.QuickReceive(f.ctx, req); err == nil || !strings.Contains(err.Error(), "unit cost supports at most four decimal places") {
		t.Fatalf("subprecision unit cost = %v", err)
	}
	if f.inv.calls != 0 || len(f.store.bills) != 0 {
		t.Fatal("invalid unit cost posted stock or created a bill")
	}
}

func TestQuickReceiveNormalizesStorableFloatNoise(t *testing.T) {
	f := newReceivingFixture("approved")
	req := receivingtypes.QuickReceiveRequest{
		ReceiptID: "q-noise", SupplierID: "v-1", WarehouseID: "wh-1",
		Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p-1", Quantity: 1.0000000001, UnitCost: 2.0000000001}},
	}
	if _, err := f.port.QuickReceive(f.ctx, req); err != nil {
		t.Fatal(err)
	}
	lines := f.store.marked["q-noise"]
	if len(lines) != 1 || lines[0].Quantity != 1 || lines[0].UnitCost != 2 {
		t.Fatalf("stored lines = %+v", lines)
	}
	if len(f.store.bills) != 1 || f.store.bills[0].Items[0]["quantity"] != 1.0 || f.store.bills[0].Items[0]["unit_price"] != 2.0 {
		t.Fatalf("draft bills = %+v", f.store.bills)
	}
	lines[0].Quantity = 1.0000000001
	lines[0].UnitCost = 2.0000000001
	if again, err := f.port.QuickReceive(f.ctx, req); err != nil || !again.AlreadyReceived || f.inv.calls != 1 {
		t.Fatalf("legacy precision retry = %+v, err=%v, stock calls=%d", again, err, f.inv.calls)
	}
}

func TestRegisterFunctions_Permissions(t *testing.T) {
	reg := functions.NewRegistry()
	receivingservice.RegisterFunctions(reg, newReceiver(depstest.Complete(pluginkit.ServiceDeps{}), nil))
	for fn, want := range map[string]functions.Permission{
		"receivePurchaseOrder": {Resource: "purchaseorder", Action: "receive"},
		"quickReceive":         {Resource: "stocklevel", Action: plugincaps.ActionEdit},
	} {
		if got, ok := reg.GetPermission(fn); !ok || got != want {
			t.Fatalf("%s permission = %+v (%v), want %+v", fn, got, ok, want)
		}
	}
}

func TestCheckTracking(t *testing.T) {
	tracked := map[productKey]lineTracking{
		{"sn", ""}: {Serial: true},
		{"bt", ""}: {Batch: true},
	}
	line := func(product string, qty float64, tr receivingtypes.Tracking) []receiptLine {
		return []receiptLine{{ProductID: product, Quantity: qty, Tracking: tr}}
	}
	cases := []struct {
		name  string
		lines []receiptLine
		want  string
	}{
		{"serials match quantity", line("sn", 2, receivingtypes.Tracking{SerialNumbers: []string{" A1", "A2 "}}), ""},
		{"too few serials", line("sn", 3, receivingtypes.Tracking{SerialNumbers: []string{"A1", "A2"}}), "enter 3 serial numbers (got 2)"},
		{"fractional serial quantity", line("sn", 1.5, receivingtypes.Tracking{SerialNumbers: []string{"A1"}}), "whole number"},
		{"duplicate serial", line("sn", 2, receivingtypes.Tracking{SerialNumbers: []string{"A1", "A1"}}), "entered twice"},
		{"blank serial", line("sn", 1, receivingtypes.Tracking{SerialNumbers: []string{" "}}), "blank"},
		{"batch on serial item", line("sn", 1, receivingtypes.Tracking{SerialNumbers: []string{"A1"}, BatchNumber: "B"}), "not a batch"},
		{"batch with expiry", line("bt", 5, receivingtypes.Tracking{BatchNumber: "L-1", ExpiryDate: "2027-01-31"}), ""},
		{"batch missing", line("bt", 5, receivingtypes.Tracking{}), "enter its batch number"},
		{"bad expiry", line("bt", 5, receivingtypes.Tracking{BatchNumber: "L-1", ExpiryDate: "31/01/2027"}), "YYYY-MM-DD"},
		{"serials on batch item", line("bt", 1, receivingtypes.Tracking{BatchNumber: "L", SerialNumbers: []string{"A"}}), "not serial_numbers"},
		{"untracked with serials", line("plain", 1, receivingtypes.Tracking{SerialNumbers: []string{"A"}}), "does not track"},
		{"untracked plain", line("plain", 1, receivingtypes.Tracking{}), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkTracking(tc.lines, tracked)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	two := append(line("sn", 1, receivingtypes.Tracking{SerialNumbers: []string{"X"}}), line("sn", 1, receivingtypes.Tracking{SerialNumbers: []string{"X"}})...)
	if err := checkTracking(two, tracked); err == nil {
		t.Fatal("a serial on two lines must be refused")
	}
}

// Received serials and batches are registered with the stock so the goods
// can be sold; an already registered serial refuses the whole receipt.
func TestReceivePurchaseOrder_RecordsSerialsAndBatches(t *testing.T) {
	f := newReceivingFixture("approved")
	f.store.tracking["p-1"] = lineTracking{Serial: true}
	f.store.tracking["p-2"] = lineTracking{Batch: true}
	req := poReceipt(
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 2, Tracking: receivingtypes.Tracking{SerialNumbers: []string{"S-1", "S-2"}}},
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-2", Quantity: 3, Tracking: receivingtypes.Tracking{BatchNumber: "LOT-7"}},
	)
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err != nil {
		t.Fatal(err)
	}
	if !f.store.serials["S-1"] || !f.store.serials["S-2"] {
		t.Fatalf("serials %v", f.store.serials)
	}
	if got := f.store.marked["r-1"][0].SerialNumbers; len(got) != 2 {
		t.Fatalf("the receipt keeps its serials: %+v", f.store.marked["r-1"])
	}
	if got := f.inv.items[0].SerialNumbers; !slices.Equal(got, []string{"S-1", "S-2"}) || len(f.inv.items[1].SerialNumbers) != 0 {
		t.Fatalf("the stock lines carry the serials received: %+v", f.inv.items)
	}
	if got := f.inv.items[1].Batches; len(got) != 1 || got[0].BatchNumber != "LOT-7" || got[0].Quantity != 3 {
		t.Fatalf("the stock line carries the batch received: %+v", got)
	}
	retry := req
	retry.Lines = append([]receivingtypes.ReceivePurchaseOrderLine(nil), req.Lines...)
	retry.Lines[0].Tracking.SerialNumbers = []string{"S-2", "S-1"}
	replayed, err := f.port.ReceivePurchaseOrder(f.ctx, retry)
	if err != nil || !replayed.AlreadyReceived || f.inv.calls != 1 {
		t.Fatalf("reordered serial retry = %+v, err=%v, stock calls=%d", replayed, err, f.inv.calls)
	}
	retry.Lines[0].Tracking.SerialNumbers = []string{"S-1", "S-3"}
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, retry); !apperr.IsConflict(err) {
		t.Fatalf("changed serial retry err = %v, want conflict", err)
	}

	again := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1, Tracking: receivingtypes.Tracking{SerialNumbers: []string{"S-2"}}})
	again.ReceiptID = "r-2"
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, again); err == nil || !strings.Contains(err.Error(), "already registered: S-2") {
		t.Fatalf("err = %v", err)
	}
	if f.inv.calls != 1 {
		t.Fatal("a refused receipt must post no stock")
	}
}

func TestReceivePurchaseOrder_SkipsJournalOnlyWhenEveryLineIsZero(t *testing.T) {
	zero := newReceivingFixture("approved")
	zero.store.lines = []orderLine{{ID: "l-1", ProductID: "p-1", Ordered: 10, UnitCost: 0.001}}
	if _, err := zero.port.ReceivePurchaseOrder(zero.ctx, poReceipt(
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1},
	)); err != nil {
		t.Fatal(err)
	}
	if zero.inv.calls != 1 || len(zero.fin.entries) != 0 {
		t.Fatalf("zero-value receipt: stock calls %d journals %d", zero.inv.calls, len(zero.fin.entries))
	}

	valued := newReceivingFixture("approved")
	valued.store.lines = []orderLine{
		{ID: "l-1", ProductID: "p-1", Ordered: 10, UnitCost: 0.001},
		{ID: "l-2", ProductID: "p-2", Ordered: 4, UnitCost: 1},
	}
	if _, err := valued.port.ReceivePurchaseOrder(valued.ctx, poReceipt(
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1},
		receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-2", Quantity: 1},
	)); err != nil {
		t.Fatal(err)
	}
	if valued.inv.calls != 1 || len(valued.fin.entries) != 1 {
		t.Fatalf("valued line must journal: stock calls %d journals %d", valued.inv.calls, len(valued.fin.entries))
	}
}

func TestAReceiptLineWithoutANameTakesTheCatalogName(t *testing.T) {
	lines := []receiptLine{{ProductID: "p1", Quantity: 2}, {ProductID: "p2", ProductName: "As ordered", Quantity: 1}}
	tracked := map[productKey]lineTracking{{ProductID: "p1"}: {Name: "Black tea"}, {ProductID: "p2"}: {Name: "Renamed since"}}
	if err := checkTracking(lines, tracked); err != nil {
		t.Fatal(err)
	}
	if lines[0].ProductName != "Black tea" || lines[1].ProductName != "As ordered" {
		t.Fatalf("names = %q, %q", lines[0].ProductName, lines[1].ProductName)
	}
	err := checkTracking([]receiptLine{{ProductID: "p3", Quantity: 1}}, map[productKey]lineTracking{{ProductID: "p3"}: {Serial: true, Name: "Phone X1"}})
	if err == nil || !strings.Contains(err.Error(), "Phone X1") {
		t.Fatalf("refusal = %v, want the product's name", err)
	}
}
