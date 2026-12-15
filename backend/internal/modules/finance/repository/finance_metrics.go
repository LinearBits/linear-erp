package repository

// FinanceMetricsSnapshot is the document side of the finance dashboard:
// issued sales invoices and payments, in base currency. What is still owed
// comes from the receivables subledger, and balances from the ledger.
type FinanceMetricsSnapshot struct {
	InvoicesCount         int
	InvoicedTotal         float64
	PendingPaymentsAmount float64
	PendingPaymentsCount  int
	ReceivedPayments      float64
}
