package types

// InvoiceListMetricsRequest is getInvoiceMetrics' payload. InvoiceType is the
// list page's invoice_type (sales, purchase, or empty for every type). Scope
// comes from the session.
type InvoiceListMetricsRequest struct {
	InvoiceType string `json:"invoice_type,omitempty"`
}

// InvoiceListMetricsSnapshot is a scoped SQL aggregate for invoice list KPIs.
type InvoiceListMetricsSnapshot struct {
	TotalCount        int64              `json:"total_count"`
	PaidCount         int64              `json:"paid_count"`
	OpenCount         int64              `json:"open_count"`
	TotalAmount       float64            `json:"total_amount"` // in the company base currency
	AmountsByCurrency map[string]float64 `json:"amounts_by_currency"`
}
