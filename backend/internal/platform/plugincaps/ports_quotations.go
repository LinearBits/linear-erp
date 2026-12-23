package plugincaps

import "context"

// CapQuotationDrafts is starting a quotation from another module's record.
const CapQuotationDrafts = "sales.quotation_drafts"

// QuotationDraft is a quotation to start for a customer. Its lines are added on
// the quotation.
type QuotationDraft struct {
	CustomerID string
	Notes      string
}

// QuotationRef names a quotation.
type QuotationRef struct {
	ID     string
	Number string
}

// QuotationDraftPort is provided by sales.
type QuotationDraftPort interface {
	// DraftQuotation starts an empty quotation in the caller's transaction and
	// scope. The caller of the function needs the right to create quotations.
	DraftQuotation(ctx context.Context, draft QuotationDraft) (QuotationRef, error)
}
