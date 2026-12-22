//go:build integration

package http_test

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

func (f *payablesFixture) invoice(id string) map[string]any {
	f.t.Helper()
	row, err := f.crud.Get(f.ctx, "Invoice", id)
	f.must("read invoice", err)
	return row
}

// owed is what the open items say the company owes its suppliers.
func (f *payablesFixture) owed() float64 {
	f.t.Helper()
	open, err := f.fin.GetOpenItems(f.ctx, financetypes.GetOpenItemsRequest{Side: "payable"})
	f.must("open items", err)
	return open.Total
}

// A supplier's credit takes its amount and tax back off the accounts and the
// tax rate its bill line was booked at, and off what is owed.
func TestSupplierCreditNote(t *testing.T) {
	f := newPayablesFixture(t)
	bill, err := f.bill(f.supplier("Office World", "standard"), "sent",
		map[string]any{"description": "November rent", "quantity": 1, "unit_price": 100, "expense_category": "Rent"},
		map[string]any{"description": "Laptop", "quantity": 2, "unit_price": 500, "fixed_asset": true, "asset_category": "computers"},
		map[string]any{"description": "Books, no tax charged", "quantity": 1, "unit_price": 50, "tax_rate": 0},
	)
	f.must("issue the bill", err)
	billID := crud.Stringify(bill["id"])
	f.wantBalances("bill", map[string]float64{"6100": 100, "1500": 1000, "6900": 50, "1250": 154, "2000": -1304})

	credit := func(key string, lines ...any) map[string]any {
		return map[string]any{"bill_id": billID, "reason": "Agreed price correction", "supplier_reference": "CR-9", "idempotency_key": key, "lines": lines}
	}
	status, note, body := f.call("createSupplierCreditNote", credit("k-1", map[string]any{"line": 0, "amount": 40}, map[string]any{"line": 2, "amount": 10}))
	if status != http.StatusOK || note["total"] != 55.6 || note["applied_to_bill"] != 55.6 || note["bill_balance"] != 1248.4 ||
		!strings.HasPrefix(crud.Stringify(note["credit_note_number"]), "PCN-") {
		t.Fatalf("credit = %d %s", status, body)
	}
	f.wantBalances("credited", map[string]float64{"6100": 60, "6900": 40, "1500": 1000, "1250": 148.4, "2000": -1248.4})
	if owed := f.owed(); math.Abs(owed-1248.4) > 0.005 {
		t.Fatalf("owed after the credit = %v", owed)
	}

	// The same request again is the same note; its key does not book another.
	status, again, body := f.call("createSupplierCreditNote", credit("k-1", map[string]any{"line": 0, "amount": 40}, map[string]any{"line": 2, "amount": 10}))
	if status != http.StatusOK || again["credit_note_id"] != note["credit_note_id"] || again["already_recorded"] != true {
		t.Fatalf("repeated = %d %s", status, body)
	}
	if status, _, body = f.call("createSupplierCreditNote", credit("k-1", map[string]any{"line": 0, "amount": 41})); status != http.StatusConflict {
		t.Fatalf("a used key = %d %s", status, body)
	}
	for name, lines := range map[string][]any{
		"more than is left of the line": {map[string]any{"line": 0, "amount": 60.01}},
		"a line the bill does not have": {map[string]any{"line": 7, "amount": 1}},
		"a line twice":                  {map[string]any{"line": 0, "amount": 1}, map[string]any{"line": 0, "amount": 1}},
		"nothing":                       {map[string]any{"line": 0, "amount": 0}},
	} {
		if status, _, body := f.call("createSupplierCreditNote", credit("k-"+name, lines...)); status != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s", name, status, body)
		}
	}
	f.wantBalances("refused", map[string]float64{"2000": -1248.4})

	// Two people credit the 60 left of the rent at once: one of them does.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := postAssetFunction(t, f.functions, "createSupplierCreditNote", credit(fmt.Sprintf("race-%d", i), map[string]any{"line": 0, "amount": 60}))
			codes[i] = rec.Code
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusOK+http.StatusUnprocessableEntity {
		t.Fatalf("two at once = %v", codes)
	}
	f.wantBalances("credited once", map[string]float64{"6100": 0, "2000": -1180})

	// A credit on the laptops lowers what they cost; one for all of it takes
	// them off the register, and cancelling it puts them back.
	status, note, body = f.call("createSupplierCreditNote", credit("k-asset", map[string]any{"line": 1, "amount": 200}))
	if asset := f.asset(billID); status != http.StatusOK || conv.ToFloat64(asset["purchase_cost"]) != 800 || conv.ToFloat64(asset["current_value"]) != 800 {
		t.Fatalf("asset credit = %d %s, asset %v", status, body, asset)
	}
	status, rest, body := f.call("createSupplierCreditNote", credit("k-asset-2", map[string]any{"line": 1, "amount": 800}))
	if asset := f.asset(billID); status != http.StatusOK || asset["status"] != "disposed" || conv.ToFloat64(asset["purchase_cost"]) != 0 {
		t.Fatalf("full asset credit = %d %s, asset %v", status, body, asset)
	}
	f.wantBalances("asset credited", map[string]float64{"1500": 0, "2000": -40, "1250": 0})
	if _, err := f.fin.Invoices().Update(f.ctx, billID, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("cancelled a bill under its credit notes")
	}
	for _, id := range []any{rest["credit_note_id"], note["credit_note_id"]} {
		_, err := f.fin.Invoices().Update(f.ctx, crud.Stringify(id), map[string]any{"status": "cancelled"})
		f.must("cancel the credit note", err)
	}
	if asset := f.asset(billID); asset["status"] != "active" || conv.ToFloat64(asset["purchase_cost"]) != 1000 || conv.ToFloat64(asset["current_value"]) != 1000 {
		t.Fatalf("asset after cancelling its credits = %v", asset)
	}
	f.wantBalances("credits cancelled", map[string]float64{"1500": 1000, "2000": -1180, "1250": 140})

	// Another company cannot read or credit the bill.
	other := newPayablesFixture(t)
	if status, _, body := other.call("previewSupplierCreditNote", map[string]any{"bill_id": billID}); status != http.StatusNotFound {
		t.Fatalf("another company's preview = %d %s", status, body)
	}
	if status, _, body := other.call("createSupplierCreditNote", credit("k-other")); status != http.StatusNotFound {
		t.Fatalf("another company's credit = %d %s", status, body)
	}
}

// A draft credit note changes nothing until it is issued, and the last credit
// of a bill priced with tax leaves nothing owed on it.
func TestSupplierCreditNoteDraftAndFullCredit(t *testing.T) {
	f := newPayablesFixture(t)
	supplier := f.supplier("Wholesale", "standard")
	bill, err := f.fin.Invoices().Create(f.ctx, map[string]any{
		"invoice_type": "purchase", "status": "sent", "supplier_id": supplier, "discount": 3, "raw_payload": map[string]any{"prices_include_tax": true},
		"items": []any{
			map[string]any{"description": "Cleaning", "quantity": 3, "unit_price": 11.11},
			map[string]any{"description": "Waste", "quantity": 1, "unit_price": 7.77},
			map[string]any{"description": "Keys", "quantity": 1, "unit_price": 0.35},
		},
	})
	f.must("issue the bill", err)
	billID, total := crud.Stringify(bill["id"]), conv.ToFloat64(bill["total"])

	status, draft, body := f.call("createSupplierCreditNote", map[string]any{
		"bill_id": billID, "reason": "Late", "draft": true, "idempotency_key": "d-1", "lines": []any{map[string]any{"line": 0, "amount": 5}},
	})
	if status != http.StatusOK || draft["status"] != "draft" || draft["bill_balance"] != total {
		t.Fatalf("draft = %d %s", status, body)
	}
	_, preview, body := f.call("previewSupplierCreditNote", map[string]any{"bill_id": billID})
	if drafts, _ := preview["drafts"].([]any); len(drafts) != 1 || preview["credited"] != 0.0 {
		t.Fatalf("preview = %s", body)
	}
	_, err = f.fin.Invoices().Update(f.ctx, crud.Stringify(draft["credit_note_id"]), map[string]any{"status": "sent"})
	f.must("issue the draft", err)

	status, note, body := f.call("createSupplierCreditNote", map[string]any{"bill_id": billID, "reason": "Never delivered", "idempotency_key": "all"})
	if status != http.StatusOK || note["bill_balance"] != 0.0 || note["left_with_supplier"] != 0.0 {
		t.Fatalf("credit what is left of %v = %d %s", total, status, body)
	}
	if got := f.invoice(billID)["status"]; got != "paid" {
		t.Fatalf("the credited bill is %v", got)
	}
	f.wantBalances("fully credited", map[string]float64{"6900": 0, "1250": 0, "2000": 0})
	if status, _, body := f.call("createSupplierCreditNote", map[string]any{"bill_id": billID, "reason": "Again", "idempotency_key": "more"}); status != http.StatusUnprocessableEntity || !strings.Contains(body, "already fully credited") {
		t.Fatalf("credited past the bill = %d %s", status, body)
	}

	// A credit on a paid bill stays with the supplier and settles the next one.
	paid, err := f.bill(supplier, "sent", map[string]any{"description": "Paint", "quantity": 1, "unit_price": 100})
	f.must("bill", err)
	_, err = f.fin.Payments().Create(f.ctx, map[string]any{
		"payment_type": "disbursement", "payment_method": "bank_transfer", "status": "completed", "amount": 114,
		"supplier_id": supplier, "reference_id": paid["id"], "reference_type": "invoice",
	})
	f.must("pay it", err)
	if status, note, body = f.call("createSupplierCreditNote", map[string]any{"bill_id": paid["id"], "reason": "Rebate", "idempotency_key": "rebate", "lines": []any{map[string]any{"line": 0, "amount": 50}}}); status != http.StatusOK || note["left_with_supplier"] != 57.0 {
		t.Fatalf("rebate = %d %s", status, body)
	}
	next, err := f.bill(supplier, "sent", map[string]any{"description": "Brushes", "quantity": 1, "unit_price": 100})
	f.must("next bill", err)
	if due := conv.ToFloat64(f.invoice(crud.Stringify(next["id"]))["balance_due"]); due != 57 {
		t.Fatalf("the next bill owes %v, want the rebate taken off", due)
	}
	f.wantBalances("rebate used", map[string]float64{"2000": -57})
}
