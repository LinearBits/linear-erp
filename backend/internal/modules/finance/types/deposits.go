package types

import "time"

// DepositUse is part of a deposit that is no longer held: applied to an
// invoice, refunded, or kept (plugincaps.DepositApplied, ...). TaxAmount is
// its share of the output tax booked when the deposit came in; a kept part's
// tax stays booked.
type DepositUse struct {
	ID             string
	TenantID       string
	CompanyID      string
	DepositID      string
	Kind           string
	Amount         float64
	TaxAmount      float64
	UsedOn         time.Time
	InvoiceID      string
	AllocationID   string
	RefundID       string
	SaleID         string
	AccountID      string
	Reason         string
	IdempotencyKey string
	CreatedBy      string
	Voided         bool
}

// OrderSettlement is what a sales order's issued invoices bill, what of it is
// settled and what is still due.
type OrderSettlement struct {
	Invoices int
	Invoiced float64
	Settled  float64
	Due      float64
}
