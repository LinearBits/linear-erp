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
	for _, flag := range []string{"track_serial_numbers", "track_batches"} {
		t.Run(flag, func(t *testing.T) {
			f := newInvoiceStockFixture(t)
			f.exec(`UPDATE products SET `+flag+` = true WHERE id = $1`, f.product)

			err := f.svc.IssueInvoiceStock(f.ctx, f.document("sales", "sent"))
			if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), "serial- or batch-tracked") {
				t.Fatalf("issue = %v, want a refusal", err)
			}
			err = f.svc.RestockCreditNote(f.ctx, f.document("credit_note", "sent"))
			if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), "serial- or batch-tracked") {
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
