package types

// OpeningLine is one account of a company's opening trial balance. Label is
// how the old books name the account: it stays with the line until the line
// has an account of this company.
type OpeningLine struct {
	AccountID   string  `json:"account_id,omitempty"`
	Label       string  `json:"label,omitempty"`
	AccountCode string  `json:"account_code,omitempty"`
	AccountName string  `json:"account_name,omitempty"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
}

// OpeningDocument is an unpaid customer invoice or supplier bill of the old
// books, or a credit one still holds, with the amount left on it in its own
// currency. Rate is the base currency per unit of a foreign one; without it
// the company's rate on the cutover date counts.
type OpeningDocument struct {
	Side      string  `json:"side"` // receivable | payable
	Kind      string  `json:"kind"` // invoice | credit
	PartyID   string  `json:"party_id,omitempty"`
	Label     string  `json:"label,omitempty"`
	PartyName string  `json:"party_name,omitempty"`
	Number    string  `json:"number"`
	Date      string  `json:"date"`
	DueDate   string  `json:"due_date,omitempty"`
	Currency  string  `json:"currency,omitempty"`
	Rate      float64 `json:"rate,omitempty"`
	Amount    float64 `json:"amount"`
}

// Kinds of an opening document.
const (
	OpeningInvoice = "invoice"
	OpeningCredit  = "credit"
)

// SaveOpeningBalancesRequest replaces the company's draft opening balances
// (saveOpeningBalances). Revision is the one the caller read, so two people
// editing the draft do not overwrite each other; it is 0 for a new draft.
type SaveOpeningBalancesRequest struct {
	CutoverDate string            `json:"cutover_date"`
	Revision    int               `json:"revision"`
	Lines       []OpeningLine     `json:"lines"`
	Documents   []OpeningDocument `json:"documents"`
}

// PostOpeningBalancesRequest posts the draft (postOpeningBalances).
// AcceptDifference confirms that a trial balance whose debits and credits
// differ leaves the difference on opening balance equity.
type PostOpeningBalancesRequest struct {
	ID               string `json:"id"`
	Revision         int    `json:"revision"`
	AcceptDifference bool   `json:"accept_difference"`
}

// ReverseOpeningBalancesRequest takes posted opening balances back
// (reverseOpeningBalances).
type ReverseOpeningBalancesRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// DiscardOpeningBalancesRequest deletes the draft (discardOpeningBalances).
type DiscardOpeningBalancesRequest struct {
	ID string `json:"id"`
}

// OpeningProblem keeps the draft from posting. Section is where it is: date,
// lines, documents or totals. Row is the position in lines or documents, from
// 0, and absent when the problem is not of one row.
type OpeningProblem struct {
	Section string `json:"section"`
	Row     *int   `json:"row,omitempty"`
	Message string `json:"message"`
}

// OpeningControl compares what the trial balance has on receivables or
// payables with the open documents behind it. Entered is nil when the trial
// balance leaves the account out: the documents give it.
type OpeningControl struct {
	Entered    *float64 `json:"entered"`
	Documents  float64  `json:"documents"`
	Difference float64  `json:"difference"`
}

// OpeningStock is the stock value of the trial balance: Booked is the opening
// stock already in the ledger from the products' import, and Posted the rest,
// which the opening journal adds.
type OpeningStock struct {
	Entered float64 `json:"entered"`
	Booked  float64 `json:"booked"`
	Posted  float64 `json:"posted"`
}

// OpeningCheck is what posting the opening balances would do and what keeps
// it from happening. Difference is debits less credits, the documents' totals
// standing in for a receivable or payable line that was left out.
type OpeningCheck struct {
	Ready      bool             `json:"ready"`
	Problems   []OpeningProblem `json:"problems"`
	Notes      []string         `json:"notes"`
	Debit      float64          `json:"debit"`
	Credit     float64          `json:"credit"`
	Difference float64          `json:"difference"`
	Receivable OpeningControl   `json:"receivable"`
	Payable    OpeningControl   `json:"payable"`
	Stock      *OpeningStock    `json:"stock,omitempty"`
}

// OpeningBalances is a company's opening balances: the draft being prepared,
// or the posted set (getOpeningBalances and the functions that change it).
type OpeningBalances struct {
	ID          string            `json:"id"`
	Status      string            `json:"status"` // none | draft | posted
	CutoverDate string            `json:"cutover_date"`
	Revision    int               `json:"revision"`
	Lines       []OpeningLine     `json:"lines"`
	Documents   []OpeningDocument `json:"documents"`
	Check       *OpeningCheck     `json:"check,omitempty"`
	JournalID   string            `json:"journal_id,omitempty"`
	PostedAt    string            `json:"posted_at,omitempty"`
	Currency    string            `json:"currency"`
	// Reversed is the last set that was taken back, and why.
	Reversed *OpeningReversal `json:"reversed,omitempty"`
}

// OpeningReversal says when posted opening balances were taken back and why.
type OpeningReversal struct {
	CutoverDate string `json:"cutover_date"`
	ReversedAt  string `json:"reversed_at"`
	Reason      string `json:"reason"`
}
