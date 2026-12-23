package types

// ConsolidatedStatementsRequest is the payload of getConsolidatedStatements.
type ConsolidatedStatementsRequest struct {
	// CompanyIDs are the companies to add up; empty takes every company whose
	// books the caller may read.
	CompanyIDs []string `json:"company_ids"`
	DateFrom   string   `json:"date_from"`
	DateTo     string   `json:"date_to"`
	// Rates are the caller's own rates by currency code: what one unit is worth
	// in the currency of the company they work in.
	Rates map[string]float64 `json:"rates"`
}

// ConsolidatedCompany is a company the caller may read, as a column.
type ConsolidatedCompany struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
	// Included: the statements hold this company.
	Included bool `json:"included"`
	// Rate turns the company's currency into the statements'. RateDay is the
	// day it is from, empty for a rate the caller entered. 0: no rate is known.
	Rate    float64 `json:"rate"`
	RateDay string  `json:"rate_day,omitempty"`
}

// ConsolidatedLine is one account over the companies: debit less credit in each
// included company, in their order, what is taken out between them, and in all
// of them.
type ConsolidatedLine struct {
	Code    string    `json:"code"`
	Name    string    `json:"name"`
	Type    string    `json:"type"`
	Amounts []float64 `json:"amounts"`
	// Elimination is what is taken out because the companies owe or sold it to
	// each other.
	Elimination float64 `json:"elimination"`
	Total       float64 `json:"total"`
}

// Kinds of what two companies say about each other.
const (
	MismatchInvoices = "invoices" // what one has to receive and the other to pay
	MismatchSales    = "sales"    // what one sold and the other bought, before tax
	MismatchPaidFor  = "paid_for" // what one paid for the other
)

// ConsolidatedMismatch is what two included companies do not say the same
// about, in the currency of the documents. What both say is taken out of the
// statements; the difference is still in them.
type ConsolidatedMismatch struct {
	Kind string `json:"kind"`
	// CompanyID has the money to receive, sold, or paid; the other one owes it,
	// bought, or was paid for.
	CompanyID      string  `json:"company_id"`
	OtherCompanyID string  `json:"other_company_id"`
	Currency       string  `json:"currency"`
	Amount         float64 `json:"amount"`
	OtherAmount    float64 `json:"other_amount"`
	Difference     float64 `json:"difference"`
}

// ConsolidatedStatementsResponse is the trial balance and the profit and loss
// of several companies side by side with their sum, less what the companies owe
// and sold each other as far as both of them say so.
type ConsolidatedStatementsResponse struct {
	Currency  string                `json:"currency"`
	Companies []ConsolidatedCompany `json:"companies"`
	// Unreadable is how many more companies the workspace has whose books the
	// caller may not read.
	Unreadable int `json:"unreadable"`
	// MissingRates are the currencies no rate is known for. The statements are
	// empty until each has one.
	MissingRates []string           `json:"missing_rates"`
	TrialBalance []ConsolidatedLine `json:"trial_balance"`
	TotalDebit   float64            `json:"total_debit"`
	TotalCredit  float64            `json:"total_credit"`
	// ProfitLoss holds one statement per included company, in their order.
	ProfitLoss      []ProfitLossResponse `json:"profit_loss"`
	TotalProfitLoss ProfitLossResponse   `json:"total_profit_loss"`
	// EliminationProfitLoss is what is taken out of the sum of the companies'.
	EliminationProfitLoss ProfitLossResponse     `json:"elimination_profit_loss"`
	Mismatches            []ConsolidatedMismatch `json:"mismatches"`
	// OutsideLinks is how many times an included company holds something about
	// a sister company that is not in the statements. It stays in them.
	OutsideLinks int    `json:"outside_links"`
	DateFrom     string `json:"date_from"`
	DateTo       string `json:"date_to"`
}
