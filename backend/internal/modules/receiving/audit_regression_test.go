package receiving

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type conflictingBillCreator struct{}

func (conflictingBillCreator) Create(context.Context, map[string]any) (map[string]any, error) {
	return nil, &pgconn.PgError{Code: "23505"}
}

func TestQuickReceiptDoesNotLinkConflictingBill(t *testing.T) {
	store := &postgresGoodsReceiptStore{invoices: conflictingBillCreator{}}
	if err := store.CreateDraftBill(context.Background(), receiptScope{}, draftBill{ID: "bill-r1", ReceiptID: "r1"}); !pgerr.IsUniqueViolation(err) {
		t.Fatalf("duplicate bill ID returned %v; want the uniqueness error", err)
	}
}

func TestReceiveRequiresUnambiguousVariantAndMatchingLine(t *testing.T) {
	lines := []orderLine{{ID: "l1", ProductID: "p1", VariantID: "red", Ordered: 1, UnitCost: 10}, {ID: "l2", ProductID: "p1", VariantID: "blue", Ordered: 1, UnitCost: 10}}
	for _, req := range []receivingtypes.ReceivePurchaseOrderLine{
		{ProductID: "p1", Quantity: 1},
		{PurchaseOrderLineID: "l1", ProductID: "p2", Quantity: 1},
		{PurchaseOrderLineID: "l1", VariantID: "blue", Quantity: 1},
	} {
		if _, err := resolvePurchaseOrderLines([]receivingtypes.ReceivePurchaseOrderLine{req}, lines, "wh1", 0); err == nil {
			t.Errorf("ambiguous or mismatched line accepted: %v", req)
		}
	}
	if got, err := resolvePurchaseOrderLines([]receivingtypes.ReceivePurchaseOrderLine{{ProductID: "p1", VariantID: "blue", Quantity: 1}}, lines, "wh1", 0); err != nil || got[0].PurchaseOrderLineID != "l2" {
		t.Fatalf("explicit variant failed: %v, %v", got, err)
	}
}

type invalidFXFinance struct {
	plugincaps.FinancePostPort
	rate float64
}

func (f invalidFXFinance) BaseCurrencyRate(context.Context, plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	return plugincaps.BaseCurrencyRate{Foreign: true, Rate: f.rate}, nil
}

func TestReceiveRejectsInvalidExchangeRateAndStoredCost(t *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1} {
		r := &receiver{finance: invalidFXFinance{rate: value}}
		if _, err := r.baseCurrencyRate(context.Background(), receiptScope{}, "r1", "EUR", time.Now()); err == nil {
			t.Errorf("invalid exchange rate %v accepted", value)
		}
		if _, err := resolvePurchaseOrderLines([]receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l1", Quantity: 1}}, []orderLine{{ID: "l1", ProductID: "p1", Ordered: 1, UnitCost: value}}, "wh1", 0); err == nil {
			t.Errorf("invalid stored cost %v accepted", value)
		}
	}
}

func TestReceiptOverflowFailsBeforeStockMutation(t *testing.T) {
	inv := &stubInventoryPort{}
	r := &receiver{inventory: inv}
	err := r.postStockAndJournal(context.Background(), receiptScope{}, "r1", "GRN-r1", []receiptLine{
		{ProductID: "p1", Quantity: 1, UnitCost: 1e308},
		{ProductID: "p2", Quantity: 1, UnitCost: 1e308},
	}, "", time.Now())
	if err == nil || inv.calls != 0 {
		t.Fatalf("receipt overflow posted stock: calls=%d, err=%v", inv.calls, err)
	}
}

func TestReceiptBillNamesItsReceiptAndOrder(t *testing.T) {
	bill := receiptBill(receiptHead{ID: "r1", Number: "GRN-000002", PurchaseOrderNumber: "PO-000002"},
		[]receiptLine{{ProductID: "p1", Quantity: 5, UnitCost: 250}}, 2, "", "")
	if bill.ID != "bill-r1" || bill.Reference != "GRN-000002 / PO-000002" || bill.Total != 1250 {
		t.Fatalf("draft bill: %+v", bill)
	}
	quick := receiptBill(receiptHead{ID: "r2", Number: "GRN-000003"}, nil, 2, "", "")
	if quick.Reference != "GRN-000003" {
		t.Fatalf("quick receipt bill reference: %q", quick.Reference)
	}
}

// A receipt without an order bills at the costs stock went in at, before
// tax; an order's receipt bills at its order prices, on the company's basis.
func TestQuickReceiptBillStatesItsPricesExcludeTax(t *testing.T) {
	if !receiptBill(receiptHead{ID: "r2", Number: "GRN-3"}, nil, 2, "", "").PricesExcludeTax {
		t.Fatal("a quick receipt's bill does not say its costs exclude tax")
	}
	if receiptBill(receiptHead{ID: "r1", Number: "GRN-2", PurchaseOrderID: "po-1", PurchaseOrderNumber: "PO-2"}, nil, 2, "", "").PricesExcludeTax {
		t.Fatal("an order's receipt bill overrode the company's supplier price basis")
	}
}

type financeSwitchedOff struct{ plugincaps.FinancePostPort }

func (financeSwitchedOff) BaseCurrencyRate(context.Context, plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	return plugincaps.BaseCurrencyRate{}, plugincaps.ErrCapabilityUnavailable
}

// With finance switched off the receipt journal waits: an order in the
// company's own currency is received at its cost, a foreign one is refused
// with what to do.
func TestReceiveWithFinanceOff(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "currency": "EGP"})
	r := &receiver{finance: financeSwitchedOff{}, crud: crud.NewCRUDPort(repo)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	scope := receiptScope{TenantID: "t1", CompanyID: "c1"}
	if rate, err := r.baseCurrencyRate(ctx, scope, "r1", "egp", time.Now()); err != nil || rate != 1 {
		t.Fatalf("base-currency order with finance off = %v, %v", rate, err)
	}
	if _, err := r.baseCurrencyRate(ctx, scope, "r1", "USD", time.Now()); err == nil || !strings.Contains(err.Error(), "turn on Finance") {
		t.Fatalf("foreign order with finance off: %v", err)
	}
}

// An undated receipt is valued at the rate of the company's day.
func TestUndatedReceiptIsInTheCompanyZone(t *testing.T) {
	loc := time.FixedZone("ahead", 14*3600)
	got, err := receiptDate("", loc)
	if err != nil || got.Location() != loc {
		t.Fatalf("undated receipt at %v (%v), want the company's zone", got, err)
	}
}

type recordingReturnBillStore struct {
	*stubStore
	bill receiptBillDoc
	note supplierCreditNote
}

func (s *recordingReturnBillStore) ReceiptBill(context.Context, receiptScope, string) (receiptBillDoc, bool, error) {
	return s.bill, true, nil
}

func (s *recordingReturnBillStore) CreateSupplierCreditNote(_ context.Context, _ receiptScope, note supplierCreditNote) error {
	s.note = note
	return nil
}

func TestSettleReturnBill_UsesNetLineSubtotalOnIssuedInclusiveBill(t *testing.T) {
	f := newReceivingFixture("received")
	store := &recordingReturnBillStore{
		stubStore: f.store,
		// Bill had gross unit_price=114 (tax-inclusive 14%), net line subtotal=180 after discount,
		// and header subtotal=162 after 10% header discount -> credit note unit_price=81 net, subtotal=162.
		bill: receiptBillDoc{
			ID: "bill-1", Status: "sent", Currency: "USD", SupplierID: "v-1", Subtotal: 162, Total: 184.68,
			Items: []map[string]any{
				{"product_id": "p-1", "variant_id": "v-a", "quantity": 2.0, "unit_price": 114.0, "discount": 20.0, "subtotal": 180.0},
			},
		},
	}
	f.port.receipts = store
	rec := lockedReceipt{
		receiptHead: receiptHead{ID: "r-1", Number: "GRN-1", Currency: "USD", SupplierID: "v-1"},
		Lines:       []receiptLine{{ProductID: "p-1", VariantID: "v-a", ProductName: "Flour", Quantity: 2}},
	}
	_, creditID, err := f.port.settleReturnBill(
		f.ctx, receiptScope{TenantID: "t1", CompanyID: "c1"},
		receivingtypes.ReturnToSupplierRequest{ReturnID: "ret-1"},
		rec, []returnedLine{{Line: 0, Quantity: 2}}, 162, time.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if creditID != "credit-ret-1" || len(store.note.Items) != 1 {
		t.Fatalf("unexpected credit note: id=%s items=%v", creditID, store.note.Items)
	}
	item := store.note.Items[0]
	if item["unit_price"] != 81.0 || item["subtotal"] != 162.0 {
		t.Fatalf("credit note priced %v, want net unit_price=81 subtotal=162", item)
	}
}

func TestUnpackOrderLines_HandlesWhitespaceLineIDAndSkipsClosedLines(t *testing.T) {
	f := newReceivingFixture("approved")
	f.repo.Seed("ProductUnit",
		map[string]any{"id": "pu-open", "product_id": "p-1", "unit_name": "case", "units_per_pack": 6.0},
	)
	poLines := []orderLine{
		{ID: "l-closed", ProductID: "p-1", Ordered: 5, Received: 5, Unit: "box", UnitsPerPack: 12},
		{ID: "l-open", ProductID: "p-1", Ordered: 10, Received: 0, Unit: "case", UnitsPerPack: 6},
	}
	req := []receivingtypes.ReceivePurchaseOrderLine{
		{
			PurchaseOrderLineID: "   ",
			ProductID:           "p-1",
			InPacks:             receivingtypes.InPacks{UnitOfMeasure: "case", PackQuantity: 2},
		},
	}
	if err := f.port.unpackOrderLines(f.ctx, req, poLines); err != nil {
		t.Fatalf("unpackOrderLines with whitespace po_line_id and closed prior line failed: %v", err)
	}
	if req[0].Quantity != 12 || req[0].UnitsPerPack != 6 {
		t.Fatalf("unpacked = qty %v units_per_pack %v, want 12 / 6 from open line", req[0].Quantity, req[0].UnitsPerPack)
	}
}
