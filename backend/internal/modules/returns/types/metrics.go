package types

// ReturnMetricsSnapshot is a scoped SQL aggregate for return-order list KPIs.
type ReturnMetricsSnapshot struct {
	TotalCount        int64              `json:"total_count"`
	TotalAmount       float64            `json:"total_amount"`
	AmountsByCurrency map[string]float64 `json:"amounts_by_currency"`
}

// ReturnWindowMetrics are the standing returns recorded since a moment: every
// one of them, not the page of rows a list reads.
type ReturnWindowMetrics struct {
	Count          int64                 `json:"count"`
	Refunded       float64               `json:"refunded"`
	RestockingFees float64               `json:"restocking_fees"`
	ByMethod       []ReturnMethodTotal   `json:"by_method"`
	Voided         int64                 `json:"voided"`
	ByCurrency     []ReturnCurrencyTotal `json:"by_currency"`
}

// ReturnCurrencyTotal keeps every amount in the currency of its original sale.
type ReturnCurrencyTotal struct {
	Currency       string              `json:"currency"`
	Count          int64               `json:"count"`
	Refunded       float64             `json:"refunded"`
	RestockingFees float64             `json:"restocking_fees"`
	ByMethod       []ReturnMethodTotal `json:"by_method"`
}

// ReturnMethodTotal is what was paid back one way (cash, card, store credit).
type ReturnMethodTotal struct {
	Method string  `json:"method"`
	Amount float64 `json:"amount"`
	Count  int64   `json:"count"`
}
