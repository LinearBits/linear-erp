package plugincaps

import "context"

// CapInvoiceUnits is the capability key for naming the units an issued
// invoice or credit note moved, provided by finance (InvoiceUnitsPort).
const CapInvoiceUnits = "finance.invoice_units"

// InvoiceUnitsPort puts the serials and batches a person named after an
// invoice or credit note was issued on its lines, so a later credit note knows
// what was shipped and what came back.
type InvoiceUnitsPort interface {
	// NameInvoiceUnits runs in the caller's transaction and locks the
	// document. It refuses a line that is not of the product named, and a
	// credit note that takes back more of a batch than its invoice shipped.
	NameInvoiceUnits(ctx context.Context, tenantID, companyID, invoiceID string, lines []InvoiceLineUnits) error
}

// InvoiceLineUnits is what one line, counted from 0, names.
type InvoiceLineUnits struct {
	Line          int
	ProductID     string
	SerialNumbers []string
	Batches       []StockBatch
}
