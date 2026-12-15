package types

import "time"

// RevenueScheduleLine is one month of a deferred sales invoice's revenue
// schedule (revenue_schedule_lines). Amount is in the company currency:
// positive for the invoice's own months (source_type invoice), negative for
// what a credit note took off a month (source_type credit_note). Status is
// pending until the month is recognised (journal_id), then recognized;
// cancelled when its source is voided before that, reversed after.
type RevenueScheduleLine struct {
	ID                string     `json:"id"`
	TenantID          string     `json:"tenant_id"`
	CompanyID         string     `json:"company_id"`
	InvoiceID         string     `json:"invoice_id"`
	SourceType        string     `json:"source_type"`
	SourceID          string     `json:"source_id"`
	LineNo            int        `json:"line_no"`
	PeriodStart       time.Time  `json:"period_start"`
	PeriodEnd         time.Time  `json:"period_end"`
	RecognitionDate   time.Time  `json:"recognition_date"`
	Amount            float64    `json:"amount"`
	RevenueAccountID  string     `json:"revenue_account_id"`
	DeferredAccountID string     `json:"deferred_account_id"`
	Status            string     `json:"status"`
	JournalID         string     `json:"journal_id,omitempty"`
	RecognizedAt      *time.Time `json:"recognized_at,omitempty"`
	ReversalJournalID string     `json:"reversal_journal_id,omitempty"`
}

// RevenueScheduleCompany is a company with schedule lines due.
type RevenueScheduleCompany struct {
	TenantID  string
	CompanyID string
}

// GetRevenueScheduleRequest reads the revenue schedule of one invoice, of a
// subscription's invoices, or (neither given) the company's lines due from
// From on.
type GetRevenueScheduleRequest struct {
	InvoiceID      string `json:"invoice_id,omitempty"`
	SubscriptionID string `json:"subscription_id,omitempty"`
	From           string `json:"from,omitempty"`
	Limit          int    `json:"limit,omitempty"`
}

// RevenueSchedule is a revenue schedule read: its lines (at most Limit, in
// recognition order) and the totals of every line the read covers, in the
// company currency. Deferred is what is still to be recognised (pending),
// Recognized what has been, net of reversals.
type RevenueSchedule struct {
	Currency   string                `json:"currency"`
	Deferred   float64               `json:"deferred"`
	Recognized float64               `json:"recognized"`
	Cancelled  float64               `json:"cancelled"`
	Lines      []RevenueScheduleLine `json:"lines"`
}
