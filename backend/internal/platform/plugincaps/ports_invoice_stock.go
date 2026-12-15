package plugincaps

import "context"

// CapInvoiceStock is the capability key for the stock side of web sales
// invoices (inventory module).
const CapInvoiceStock = "inventory.invoice_stock"

const StockReferenceCreditNoteVoid = "credit_note_void"

// InvoiceStockPort relieves and restocks the goods of a non-POS sales invoice
// in the caller's transaction (finance calls it from the invoice save). The
// invoice row is passed as stored (items is its line array). Both calls are
// idempotent per invoice.
type InvoiceStockPort interface {
	// IssueInvoiceStock issues the invoice's stocked lines from the company's
	// warehouse at their average cost and posts Dr cost of goods sold / Cr
	// each product's inventory account.
	IssueInvoiceStock(ctx context.Context, invoice map[string]any) error
	// RestockVoidedInvoice returns what IssueInvoiceStock issued and reverses
	// its cost of goods sold.
	RestockVoidedInvoice(ctx context.Context, invoice map[string]any) error
	// RestockCreditNote puts a sales credit note's returned goods back into
	// stock and moves their cost back into inventory.
	RestockCreditNote(ctx context.Context, note map[string]any) error
	// UnstockVoidedCreditNote reverses RestockCreditNote when the credit note
	// is voided.
	UnstockVoidedCreditNote(ctx context.Context, note map[string]any) error
}
