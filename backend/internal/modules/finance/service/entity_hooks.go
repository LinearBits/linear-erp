package service

import (
	"strings"

	//nolint:depguard

	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Generic entity writes (the Journals page, invoice/payment forms, the chart
// of accounts page) go through these hooks, so the ledger rules hold on that
// path too, not only in the accounting functions.

func lowerStatus(v any) string {
	return strings.ToLower(strings.TrimSpace(crud.Stringify(v)))
}

// hookRow fails closed on a lookup error. A missing row is (nil, nil) so the
// write itself reports NotFound; a transient Get failure must not skip a
// posted-document guard.
func hookRow(row map[string]any, err error) (map[string]any, error) {
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return row, nil
}

// journalServerFields are set only by the server: the number (from the
// company's series, at posting), the posting's source reference and dedupe
// key (automatic postings are found by the key, so a client could otherwise
// take a document's posting slot) and the posting stamps.
var journalServerFields = []string{
	"journal_number", "reference_type", "reference_id", "dedupe_key", "is_auto_generated", "posted_at", "posted_by",
	"is_recurring", "recurring_frequency", "recurring_next_date", "recurring_end_date",
	"recurring_source_id", "recurring_period", "recurring_auto_post", "schedule_problem",
}

// ── Payment ────────────────────────────────────────────────────────────────

// Payments recorded through the generic API are finance's own: receipts and
// disbursements (invoice and bill payments). Sale tenders, sale-void
// reversals, return refunds and gift-card loads are written by their modules
// with the sale, void, return or load; a generic one would move drawer cash
// and what a void or return refunds.
var genericPaymentTypes = map[string]string{"receipt": paymentflow.In, "disbursement": paymentflow.Out}

var moduleReferenceTypes = map[string]bool{"sale": true, "return": true, "gift_card": true}

// ── Invoice ────────────────────────────────────────────────────────────────

// saleInvoiceLockedFields are what a sale's invoice took from its sale. It
// changes only through the sales flows (return, void, credit note), which
// also correct the sale journal; payment flows update settlements directly.
var saleInvoiceLockedFields = []string{
	"total", "subtotal", "tax", "discount", "items", "currency", "invoice_type",
	"invoice_date", "due_at", "customer_id", "supplier_id", "sale_id", "invoice_number",
	"amount_paid", "balance_due", "payment_status",
}
