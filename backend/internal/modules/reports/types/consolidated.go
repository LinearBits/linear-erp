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
// included company, in their order, and in all of them.
type ConsolidatedLine struct {
	Code    string    `json:"code"`
	Name    string    `json:"name"`
	Type    string    `json:"type"`
	Amounts []float64 `json:"amounts"`
	Total   float64   `json:"total"`
}

// ConsolidatedStatementsResponse is the trial balance and the profit and loss
// of several companies side by side with their sum. What the companies owe or
// sold each other is not taken out.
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
	DateFrom        string               `json:"date_from"`
	DateTo          string               `json:"date_to"`
}
