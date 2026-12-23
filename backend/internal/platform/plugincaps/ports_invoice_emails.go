package plugincaps

import "context"

// CapInvoiceEmails is emailing issued invoices to their customers.
const CapInvoiceEmails = "sales.invoice_emails"

// InvoiceEmailRequest asks for an issued invoice to be emailed to its customer.
type InvoiceEmailRequest struct {
	InvoiceID string
	// NotifyUserID is told when the email cannot be sent; blank tells nobody.
	NotifyUserID string
}

// InvoiceEmailPort is provided by sales.
type InvoiceEmailPort interface {
	// QueueInvoiceEmail records, in the caller's transaction and scope, that the
	// invoice is to be emailed. It goes out after that transaction commits, once
	// per invoice however often it is asked for.
	QueueInvoiceEmail(ctx context.Context, req InvoiceEmailRequest) error
}
