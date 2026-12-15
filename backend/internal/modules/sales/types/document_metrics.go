package types

// DocumentListMetricsSnapshot is a scoped SQL aggregate for sales-order or
// quotation list KPIs (count buckets plus a document-total sum).
type DocumentListMetricsSnapshot struct {
	TotalCount        int64              `json:"total_count"`
	PositiveCount     int64              `json:"positive_count"`
	PendingCount      int64              `json:"pending_count"`
	TotalAmount       float64            `json:"total_amount"`
	AmountsByCurrency map[string]float64 `json:"amounts_by_currency"`
}
