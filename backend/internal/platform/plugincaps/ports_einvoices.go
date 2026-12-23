package plugincaps

import "context"

// CapEInvoices is the electronic form (UBL XML) of issued invoices.
const CapEInvoices = "finance.einvoices"

// EInvoiceFile is an electronic invoice as a file.
type EInvoiceFile struct {
	Name, ContentType string
	Content           []byte
}

// EInvoiceCustomerFields are what an electronic invoice prints of the
// customer's record beyond a PDF of the same invoice.
var EInvoiceCustomerFields = []string{"address_line_2", "country", "postal_code", "shipping_country", "tax_exempt"}

// EInvoicePort is provided by finance.
type EInvoicePort interface {
	// EInvoiceFile is the electronic form of an issued sales invoice or credit
	// note in the caller's scope, made now when there is none yet. An invoice
	// that lacks something gives a validation error that names it. firstTime
	// says the invoice goes out for the first time: one that was made earlier is
	// then made again if the details it holds changed. It is not called inside a
	// transaction, and does not check what the caller may see.
	EInvoiceFile(ctx context.Context, invoiceID string, firstTime bool) (*EInvoiceFile, error)
}
