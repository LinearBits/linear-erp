package receiving

import (
	"context"
	"testing"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The bill a receipt leaves takes its purchase order's payment terms, so it
// falls due when the order says rather than on the receipt date.
func TestReceiptBillTakesPurchaseOrderPaymentTerms(t *testing.T) {
	f := newReceivingFixture("approved")
	f.store.po.PaymentTerms = "net_45"
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1})); err != nil {
		t.Fatal(err)
	}
	if len(f.store.bills) != 1 || f.store.bills[0].PaymentTerms != "net_45" {
		t.Fatalf("bills = %+v, want the order's net_45", f.store.bills)
	}
}

func TestReceiptBillPreservesTheApprovedExtendedCost(t *testing.T) {
	lines := []receiptLine{{ProductID: "tea", Quantity: 100_000, UnitCost: 0.9999999}}
	bill := receiptBill(receiptHead{ID: "gr", Currency: "USD"}, lines, 2, "", "")
	item := bill.Items[0]
	priced, err := docpricing.Price(context.Background(), []docpricing.Line{{
		ProductID: "tea", Quantity: item["quantity"].(float64), UnitPrice: item["unit_price"].(float64),
	}}, 0, docpricing.Pricing{Decimals: 2, TaxExempt: true}, nil)
	if err != nil || bill.Total != 99999.99 || priced.Subtotal != bill.Total {
		t.Fatalf("draft bill total %v, finance subtotal %v, error %v", bill.Total, priced.Subtotal, err)
	}
}

func TestReceiptKeepsInclusiveSupplierPriceSeparateFromInventoryCost(t *testing.T) {
	f := newReceivingFixture("approved")
	f.store.lines[0].UnitCost, f.store.lines[0].BillUnitPrice = 45, 49.5
	result, err := f.port.ReceivePurchaseOrder(f.ctx, poReceipt(receivingtypes.ReceivePurchaseOrderLine{
		PurchaseOrderLineID: "l-1", Quantity: 2,
	}))
	if err != nil || result.Total != 90 || f.inv.items[0].UnitCost != 45 || len(f.store.bills) != 1 {
		t.Fatalf("receipt stock cost = %+v, result=%+v, error=%v", f.inv.items, result, err)
	}
	item := f.store.bills[0].Items[0]
	priced, err := docpricing.Price(context.Background(), []docpricing.Line{{
		ProductID: "tea", Quantity: item["quantity"].(float64), UnitPrice: item["unit_price"].(float64),
	}}, 0, docpricing.Pricing{Decimals: 2, PricesIncludeTax: true}, func(_ context.Context, _ []docpricing.Line, amounts []float64, inclusive bool) ([]plugincaps.LineTax, error) {
		if !inclusive || amounts[0] != 99 {
			t.Fatalf("finance was asked to reprice the stock cost: %v, %t", amounts, inclusive)
		}
		return []plugincaps.LineTax{{Tax: 9}}, nil
	})
	if err != nil || priced.Subtotal != 90 || priced.Total != 99 {
		t.Fatalf("repriced bill = %+v, %v", priced, err)
	}
}

func TestPartialReceiptAllocatesInclusiveSupplierPriceAcrossSplitLines(t *testing.T) {
	const unitCost = 1.0 / 3
	lines := []receiptLine{
		{PurchaseOrderLineID: "po-line", Quantity: 1, UnitCost: unitCost},
		{PurchaseOrderLineID: "po-line", Quantity: 1, UnitCost: unitCost},
	}
	order := []orderLine{{ID: "po-line", Ordered: 3, Received: 1, UnitCost: unitCost, BillUnitPrice: 1.15 / 3}}
	if err := applyPurchaseBillAmounts(lines, order, map[string]receiptBillHistory{"po-line": {Quantity: 1, Amount: 0.38}}, 2); err != nil {
		t.Fatal(err)
	}
	bill := receiptBill(receiptHead{Currency: "USD"}, lines, 2, "", "")
	if bill.Total != 0.77 || bill.Items[0]["unit_price"] != 0.39 || bill.Items[1]["unit_price"] != 0.38 {
		t.Fatalf("bills after the first 0.38 receipt = %+v, want 0.39 + 0.38", bill)
	}
	if lines[0].UnitCost != unitCost || lines[1].UnitCost != unitCost {
		t.Fatalf("stock costs changed to %v and %v", lines[0].UnitCost, lines[1].UnitCost)
	}
}

// Terms finance cannot read are left off the bill rather than failing the
// receipt; finance then uses the supplier's or the company's.
func TestBillPaymentTerms(t *testing.T) {
	for raw, want := range map[string]string{
		"net_30": "net_30", "Net 15": "Net 15", "30": "30", "immediate": "immediate", "2/10 net 30": "2/10 net 30",
		"": "", "50% advance": "", "net_0": "", "net_9999": "",
	} {
		if got := billPaymentTerms(raw); got != want {
			t.Errorf("billPaymentTerms(%q) = %q, want %q", raw, got, want)
		}
	}
}

// With "Draft a bill for every receipt" off, a receipt posts stock and its
// journal but leaves no bill: accounts payable enters the supplier's invoice.
func TestReceiptWithoutAutoBill(t *testing.T) {
	f := newReceivingFixture("approved")
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "pur-bill", "tenant_id": "t1", "company_id": "c1",
		"category": "purchasing", "setting_key": "auto_bill_on_receipt", "setting_value": "false",
	})
	out, err := f.port.ReceivePurchaseOrder(f.ctx, poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 2}))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.store.bills) != 0 || out.BillID != "" {
		t.Fatalf("bills = %+v, bill id %q; want none", f.store.bills, out.BillID)
	}
	if f.inv.calls != 1 || len(f.fin.entries) != 1 {
		t.Fatalf("stock calls %d, journals %d; want the receipt posted", f.inv.calls, len(f.fin.entries))
	}

	f.store.quick = quickReceipt{receiptHead: receiptHead{WarehouseID: "wh-reg", SupplierName: "Acme", Currency: "EGP"}}
	quick, err := f.port.QuickReceive(f.ctx, receivingtypes.QuickReceiveRequest{
		ReceiptID: "q-1", SupplierID: "v-1", RegisterID: "reg-1",
		Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p1", Quantity: 1, UnitCost: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.store.bills) != 0 || quick.BillID != "" {
		t.Fatalf("quick receipt bills = %+v, bill id %q; want none", f.store.bills, quick.BillID)
	}
}

func TestReceiptReplayReportsPersistedBillAfterSettingChanges(t *testing.T) {
	for _, initial := range []string{"true", "false"} {
		t.Run(initial, func(t *testing.T) {
			f := newReceivingFixture("approved")
			f.repo.Seed("SystemSetting", map[string]any{
				"id": "pur-bill", "tenant_id": "t1", "company_id": "c1",
				"category": "purchasing", "setting_key": "auto_bill_on_receipt", "setting_value": initial,
			})
			order := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 2})
			postedOrder, err := f.port.ReceivePurchaseOrder(f.ctx, order)
			if err != nil {
				t.Fatal(err)
			}
			f.store.quick = quickReceipt{receiptHead: receiptHead{WarehouseID: "wh-reg", SupplierName: "Acme", Currency: "EGP"}}
			quick := receivingtypes.QuickReceiveRequest{
				ReceiptID: "q-1", SupplierID: "v-1", RegisterID: "reg-1",
				Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p1", Quantity: 1, UnitCost: 2}},
			}
			postedQuick, err := f.port.QuickReceive(f.ctx, quick)
			if err != nil {
				t.Fatal(err)
			}
			changed := "true"
			if initial == "true" {
				changed = "false"
			}
			if _, err = crud.NewCRUDPort(f.repo).Update(f.ctx, "SystemSetting", "pur-bill", map[string]any{"setting_value": changed}); err != nil {
				t.Fatal(err)
			}
			replayedOrder, err := f.port.ReceivePurchaseOrder(f.ctx, order)
			if err != nil || !replayedOrder.AlreadyReceived || replayedOrder.BillID != postedOrder.BillID {
				t.Fatalf("order replay: %+v, err=%v; posted bill=%q", replayedOrder, err, postedOrder.BillID)
			}
			replayedQuick, err := f.port.QuickReceive(f.ctx, quick)
			if err != nil || !replayedQuick.AlreadyReceived || replayedQuick.BillID != postedQuick.BillID {
				t.Fatalf("quick replay: %+v, err=%v; posted bill=%q", replayedQuick, err, postedQuick.BillID)
			}
			if f.inv.calls != 2 || len(f.fin.entries) != 2 {
				t.Fatalf("replay posted stock or journal again: stock=%d, journal=%d", f.inv.calls, len(f.fin.entries))
			}
		})
	}
}

// A receipt takes at most what the order still has open, unless the company
// allows an over-receipt percent: then up to that much more of each line.
func TestReceiptOverReceiptAllowance(t *testing.T) {
	f := newReceivingFixture("approved")
	// l-1 ordered 10.
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 10.5})); err == nil {
		t.Fatal("10.5 of 10 was received without an allowance")
	}

	f = newReceivingFixture("approved")
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "pur-over", "tenant_id": "t1", "company_id": "c1",
		"category": "purchasing", "setting_key": "over_receipt_pct", "setting_value": "10",
	})
	req := poReceipt(receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 11.5})
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err == nil {
		t.Fatal("11.5 of 10 was received with a 10% allowance")
	}
	req.Lines[0].Quantity = 11
	out, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil {
		t.Fatalf("11 of 10 with a 10%% allowance: %v", err)
	}
	if out.PurchaseOrderStatus != "partially_received" || f.store.lines[0].Received != 11 {
		t.Fatalf("status %q, received %v", out.PurchaseOrderStatus, f.store.lines[0].Received)
	}
	if len(f.store.bills) != 1 || f.store.bills[0].Items[0]["quantity"] != 11.0 {
		t.Fatalf("the bill bills what arrived: %+v", f.store.bills)
	}
}

// Matching by product prefers a line still short of its order over one that
// is only open by the allowance.
func TestReceiptMatchesShortLineBeforeAllowance(t *testing.T) {
	lines := []orderLine{
		{ID: "a", ProductID: "p", Ordered: 10, Received: 10, UnitCost: 1},
		{ID: "b", ProductID: "p", Ordered: 5, Received: 0, UnitCost: 1},
	}
	got, err := resolvePurchaseOrderLines([]receivingtypes.ReceivePurchaseOrderLine{{ProductID: "p", Quantity: 1}}, lines, "wh", 10)
	if err != nil || got[0].PurchaseOrderLineID != "b" {
		t.Fatalf("got %+v, %v; want line b", got, err)
	}
}

func TestReceiptNeverRoundsOverReceiptAllowanceUp(t *testing.T) {
	ordered := []orderLine{{ID: "line", ProductID: "p", Ordered: 0.0025, UnitCost: 1}}
	line := []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "line", Quantity: 0.0028}}
	if _, err := resolvePurchaseOrderLines(line, ordered, "wh", 10); err == nil {
		t.Fatal("receipt exceeded the exact 0.00275 cap")
	}
	line[0].Quantity = 0.0027
	if _, err := resolvePurchaseOrderLines(line, ordered, "wh", 10); err != nil {
		t.Fatalf("greatest storable quantity within the cap was refused: %v", err)
	}
}

// A receipt that names no warehouse goes to the company's receiving warehouse
// (Settings → Purchasing), else to its default (oldest active) warehouse.
func TestReceiptDefaultsToReceivingWarehouse(t *testing.T) {
	line := receivingtypes.ReceivePurchaseOrderLine{PurchaseOrderLineID: "l-1", Quantity: 1}
	f := newReceivingFixture("approved")
	f.store.defaultWarehouse = "wh-oldest"
	req := poReceipt(line)
	req.WarehouseID = ""
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err != nil {
		t.Fatal(err)
	}
	if got := f.store.receiptHeads["r-1"].WarehouseID; got != "wh-oldest" {
		t.Fatalf("receipt warehouse = %q, want the company default", got)
	}

	f = newReceivingFixture("approved")
	f.store.defaultWarehouse = "wh-oldest"
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "pur-wh", "tenant_id": "t1", "company_id": "c1",
		"category": "purchasing", "setting_key": "default_warehouse_id", "setting_value": `"wh-back"`,
	})
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); err != nil {
		t.Fatal(err)
	}
	if got := f.store.receiptHeads["r-1"].WarehouseID; got != "wh-back" {
		t.Fatalf("receipt warehouse = %q, want the receiving warehouse setting", got)
	}

	f.store.quick = quickReceipt{receiptHead: receiptHead{SupplierName: "Acme", Currency: "EGP"}}
	if _, err := f.port.QuickReceive(f.ctx, receivingtypes.QuickReceiveRequest{
		ReceiptID: "q-1", SupplierID: "v-1",
		Lines: []receivingtypes.QuickReceiveLine{{ProductID: "p1", Quantity: 1, UnitCost: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.inv.items[len(f.inv.items)-1].WarehouseID; got != "wh-back" {
		t.Fatalf("quick receipt stock went to %q, want the receiving warehouse", got)
	}
}
