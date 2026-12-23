//go:build integration

package service_test

import (
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (f *invoiceStockFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, query, args...); err != nil {
		f.t.Fatal(err)
	}
}

// An invoice or credit note that does not name the serials or batches it
// moves is refused with nothing moved: the units would leave stock while
// their serial rows stayed available and could be sold again.
func TestTrackedInvoiceAndCreditNoteWithoutPicksAreRefused(t *testing.T) {
	for flag, want := range map[string]string{"track_serial_numbers": "tracked by serial number", "track_batches": "tracked by batch"} {
		t.Run(flag, func(t *testing.T) {
			f := newInvoiceStockFixture(t)
			f.exec(`UPDATE products SET `+flag+` = true WHERE id = $1`, f.product)

			err := f.svc.IssueInvoiceStock(f.ctx, f.document("sales", "sent"))
			if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), want) {
				t.Fatalf("issue = %v, want a refusal", err)
			}
			err = f.svc.RestockCreditNote(f.ctx, f.document("credit_note", "sent"))
			if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), want) {
				t.Fatalf("restock = %v, want a refusal", err)
			}
			if got := f.onHand(); got != 100 {
				t.Fatalf("a refused document moved stock: on hand = %v", got)
			}
		})
	}
}

// An invoice issued before its product's picks were recorded can still be
// voided: refusing would leave it issued for ever.
func TestTrackedInvoiceIssuedWithoutPicksCanStillBeVoided(t *testing.T) {
	f := newInvoiceStockFixture(t)
	invoice, note := f.document("sales", "sent"), f.document("credit_note", "sent")
	if err := f.svc.IssueInvoiceStock(f.ctx, invoice); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RestockCreditNote(f.ctx, note); err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE products SET track_serial_numbers = true WHERE id = $1`, f.product)
	if err := f.svc.UnstockVoidedCreditNote(f.ctx, note); err != nil {
		t.Fatalf("void credit note: %v", err)
	}
	if err := f.svc.RestockVoidedInvoice(f.ctx, invoice); err != nil {
		t.Fatalf("void invoice: %v", err)
	}
	if got := f.onHand(); got != 100 {
		t.Fatalf("on hand after both voids = %v, want 100", got)
	}
}

// Goods an invoice shipped before picks were recorded come back the way they
// left, as a quantity: no serial is on record as sold on it, and an adjustment
// refuses one that is still available.
func TestTrackedGoodsShippedWithoutPicksComeBackByCreditNote(t *testing.T) {
	for _, flag := range []string{"track_serial_numbers", "track_batches"} {
		t.Run(flag, func(t *testing.T) {
			f := newInvoiceStockFixture(t)
			invoice := f.document("sales", "sent")
			if err := f.svc.IssueInvoiceStock(f.ctx, invoice); err != nil {
				t.Fatal(err)
			}
			f.exec(`UPDATE products SET `+flag+` = true WHERE id = $1`, f.product)
			shipped := f.onHand()

			note := f.document("credit_note", "sent")
			note["credited_invoice_id"] = invoice["id"]
			for range 2 {
				if err := f.svc.RestockCreditNote(f.ctx, note); err != nil {
					t.Fatalf("restock: %v", err)
				}
			}
			if got := f.onHand(); got != 100 {
				t.Fatalf("on hand after the credit note = %v, want 100", got)
			}
			if err := f.svc.UnstockVoidedCreditNote(f.ctx, note); err != nil {
				t.Fatal(err)
			}
			if got := f.onHand(); got != shipped {
				t.Fatalf("on hand after voiding the credit note = %v, want %v", got, shipped)
			}
		})
	}
}

// Serials and batches named on an invoice leave with it, come back with its
// credit note, go out again when that is voided and return when the invoice is.
func TestTrackedInvoiceMovesItsSerialsAndBatches(t *testing.T) {
	t.Run("serials", func(t *testing.T) {
		f := newInvoiceStockFixture(t)
		f.exec(`UPDATE products SET track_serial_numbers = true WHERE id = $1`, f.product)
		for _, sn := range []string{"SN-1", "SN-2", "SN-3"} {
			f.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
				VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5, 'available')`, f.tenantID, f.companyID, f.product, f.warehouse, sn)
		}
		status := func(step string, want map[string]string) {
			t.Helper()
			for sn, state := range want {
				var got, invoice string
				if err := f.pool.QueryRow(f.ctx, `SELECT status, COALESCE(invoice_id, '') FROM serial_numbers WHERE product_id = $1 AND serial = $2`, f.product, sn).Scan(&got, &invoice); err != nil {
					t.Fatal(err)
				}
				if got != state || (got == "sold") != (invoice != "") {
					t.Fatalf("%s: %s is %s (invoice %q), want %s", step, sn, got, invoice, state)
				}
			}
		}
		invoice := f.document("sales", "sent")
		line := invoice["items"].([]any)[0].(map[string]any)
		line["serial_numbers"] = []string{"SN-1", "SN-9"}
		if err := f.svc.IssueInvoiceStock(f.ctx, invoice); err == nil || !strings.Contains(err.Error(), "SN-9 is not registered") {
			t.Fatalf("issue with an unknown serial = %v", err)
		}
		if got := f.onHand(); got != 100 {
			t.Fatalf("a refused invoice moved stock: %v", got)
		}
		line["serial_numbers"] = []string{"SN-1", "SN-2"}
		for range 2 {
			if err := f.svc.IssueInvoiceStock(f.ctx, invoice); err != nil {
				t.Fatal(err)
			}
		}
		status("issued", map[string]string{"SN-1": "sold", "SN-2": "sold", "SN-3": "available"})
		second := f.document("sales", "sent")
		second["items"].([]any)[0].(map[string]any)["serial_numbers"] = []string{"SN-2", "SN-3"}
		if err := f.svc.IssueInvoiceStock(f.ctx, second); err == nil || !strings.Contains(err.Error(), "SN-2 is not available") {
			t.Fatalf("selling a serial twice = %v", err)
		}

		note := f.document("credit_note", "sent")
		note["credited_invoice_id"] = invoice["id"]
		back := note["items"].([]any)[0].(map[string]any)
		back["quantity"], back["serial_numbers"] = 1, []string{"SN-3"}
		if err := f.svc.RestockCreditNote(f.ctx, note); !apperr.IsConflict(err) {
			t.Fatalf("returning a serial the invoice did not sell = %v, want conflict", err)
		}
		back["serial_numbers"] = []string{"SN-2"}
		for range 2 {
			if err := f.svc.RestockCreditNote(f.ctx, note); err != nil {
				t.Fatal(err)
			}
		}
		status("credited", map[string]string{"SN-1": "sold", "SN-2": "available"})
		if err := f.svc.RestockVoidedInvoice(f.ctx, invoice); !apperr.IsConflict(err) {
			t.Fatalf("voiding an invoice whose serial already came back = %v, want conflict", err)
		}
		for range 2 {
			if err := f.svc.UnstockVoidedCreditNote(f.ctx, note); err != nil {
				t.Fatal(err)
			}
		}
		status("credit note voided", map[string]string{"SN-1": "sold", "SN-2": "sold"})
		for range 2 {
			if err := f.svc.RestockVoidedInvoice(f.ctx, invoice); err != nil {
				t.Fatal(err)
			}
		}
		status("invoice voided", map[string]string{"SN-1": "available", "SN-2": "available", "SN-3": "available"})
		if got := f.onHand(); got != 100 {
			t.Fatalf("on hand = %v, want 100", got)
		}
	})

	t.Run("batches", func(t *testing.T) {
		f := newBatchFixture(t)
		f.move("goods_receipt", "gr-1", f.warehouse, 5, units("A", 3), units("B", 2))
		invoice := f.document("sales", "sent")
		line := invoice["items"].([]any)[0].(map[string]any)
		line["batches"] = []any{map[string]any{"batch_number": "A", "quantity": 1}}
		if err := f.svc.IssueInvoiceStock(f.ctx, invoice); err == nil || !strings.Contains(err.Error(), "must add up to 2") {
			t.Fatalf("batches short of the line = %v", err)
		}
		line["batches"] = []any{map[string]any{"batch_number": "A", "quantity": 1}, map[string]any{"batch_number": "B", "quantity": 1}}
		if err := f.svc.IssueInvoiceStock(f.ctx, invoice); err != nil {
			t.Fatal(err)
		}
		f.wantBatch("issued", "A", 2, 2, 0)
		note := f.document("credit_note", "sent")
		note["credited_invoice_id"] = invoice["id"]
		back := note["items"].([]any)[0].(map[string]any)
		back["quantity"], back["batches"] = 1, []any{map[string]any{"batch_number": "B", "quantity": 1}}
		if err := f.svc.RestockCreditNote(f.ctx, note); err != nil {
			t.Fatal(err)
		}
		f.wantBatch("credited", "B", 2, 2, 0)
		for range 2 {
			if err := f.svc.UnstockVoidedCreditNote(f.ctx, note); err != nil {
				t.Fatal(err)
			}
		}
		f.wantBatch("credit note voided", "B", 1, 1, 0)
		for range 2 {
			if err := f.svc.RestockVoidedInvoice(f.ctx, invoice); err != nil {
				t.Fatal(err)
			}
		}
		f.wantBatch("invoice voided", "A", 3, 3, 0)
		f.wantBatch("invoice voided", "B", 2, 2, 0)
	})
}
