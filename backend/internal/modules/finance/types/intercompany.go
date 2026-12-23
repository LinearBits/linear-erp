package types

import "time"

// SisterLink says which customer and which supplier of a company is another
// company of the workspace.
type SisterLink struct {
	CompanyID        string `json:"company_id"`
	PartnerCompanyID string `json:"partner_company_id"`
	CustomerID       string `json:"customer_id"`
	SupplierID       string `json:"supplier_id"`
}

// SisterCompany is another company of the workspace as the company at work
// knows it. Known is false for a person without a role in the other company:
// they learn that the customer or supplier is one, and nothing else.
type SisterCompany struct {
	Known        bool   `json:"known"`
	CompanyID    string `json:"company_id,omitempty"`
	Name         string `json:"name,omitempty"`
	Currency     string `json:"currency,omitempty"`
	CustomerID   string `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	SupplierID   string `json:"supplier_id"`
	SupplierName string `json:"supplier_name"`
	// CustomerThere and SupplierThere: the other company has marked this one as
	// a customer, and as a supplier.
	CustomerThere bool `json:"customer_there"`
	SupplierThere bool `json:"supplier_there"`
	// CanPay: the caller may book money there.
	CanPay bool `json:"can_pay"`
	// OwedToUs and OwedByUs are what one paid for the other and is not paid
	// back yet, by currency.
	OwedToUs []SisterBalance `json:"owed_to_us"`
	OwedByUs []SisterBalance `json:"owed_by_us"`
}

type SisterBalance struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
}

type SisterCompanies struct {
	Companies []SisterCompany `json:"companies"`
}

// SetSisterCompanyRequest says which customer and supplier the other company
// is. Both empty: it is no longer marked.
type SetSisterCompanyRequest struct {
	CompanyID  string `json:"company_id"`
	CustomerID string `json:"customer_id,omitempty"`
	SupplierID string `json:"supplier_id,omitempty"`
}

// States of an invoice and the bill made from it in the other company.
const (
	SisterDocMatched   = "matched"
	SisterDocNoBill    = "no_bill"
	SisterDocDraft     = "draft_bill"
	SisterDocDiffers   = "differs"
	SisterDocCancelled = "cancelled"
	SisterDocNoInvoice = "no_invoice"
)

// SisterDocumentRequest names an invoice, a bill or a credit note.
type SisterDocumentRequest struct {
	InvoiceID string `json:"invoice_id"`
}

// SisterPaper is one side of a linked pair.
type SisterPaper struct {
	ID       string  `json:"id"`
	Number   string  `json:"number"`
	Type     string  `json:"type"`
	Status   string  `json:"status"`
	Date     string  `json:"date"`
	Currency string  `json:"currency"`
	Total    float64 `json:"total"`
}

// SisterDocument is what a company's invoice or bill has to do with a sister
// company. Known false: the other party is one, and the caller may not read it.
type SisterDocument struct {
	Sister bool   `json:"sister"`
	Known  bool   `json:"known"`
	Name   string `json:"name,omitempty"`
	State  string `json:"state,omitempty"`
	// CompanyID is the other company; Other its side, once there is one.
	CompanyID string       `json:"company_id,omitempty"`
	Other     *SisterPaper `json:"other,omitempty"`
	// CanDraft: the caller may make the other side now. Why not is in Reason.
	CanDraft bool   `json:"can_draft"`
	Reason   string `json:"reason,omitempty"`
	// SellsGoods: some lines are products. They are billed as text there, since
	// goods kept in stock are received before they are billed.
	SellsGoods bool `json:"sells_goods"`
}

// SisterDocumentRow is an invoice between two sister companies whose two sides
// do not say the same.
type SisterDocumentRow struct {
	State string `json:"state"`
	// Direction is out for an invoice the company at work issued, in for one
	// issued to it.
	Direction string       `json:"direction"`
	CompanyID string       `json:"company_id"`
	Name      string       `json:"name"`
	Invoice   *SisterPaper `json:"invoice"`
	Bill      *SisterPaper `json:"bill"`
}

type SisterDocuments struct {
	Rows []SisterDocumentRow `json:"rows"`
	// More: there are more than the list holds.
	More bool `json:"more"`
	// Unreadable is how many sister companies the caller may not compare with.
	Unreadable int `json:"unreadable"`
}

// DraftSisterBillRequest makes the other side of an invoice or credit note as a
// draft in the company it was issued to. CompanyID names the company that
// issued it when that is not the one at work.
type DraftSisterBillRequest struct {
	InvoiceID string `json:"invoice_id"`
	CompanyID string `json:"company_id,omitempty"`
}

type DraftSisterBillResult struct {
	CompanyID string      `json:"company_id"`
	Name      string      `json:"name"`
	Bill      SisterPaper `json:"bill"`
	// AlreadyThere: the bill had been made or typed in before, and was linked.
	AlreadyThere bool `json:"already_there"`
	// Differs: its total is not the invoice's.
	Differs    bool `json:"differs"`
	SellsGoods bool `json:"sells_goods"`
}

// Kinds of a payment between sister companies.
const (
	SisterPaysBill    = "bill"
	SisterPaysExpense = "expense"
	SisterSendsMoney  = "advance"
	SisterPaysBack    = "repayment"
)

const (
	SisterPaymentPosted = "posted"
	SisterPaymentVoided = "voided"
)

// RecordSisterPaymentRequest books money the company at work paid for another
// company, or paid back to it, in both sets of books.
type RecordSisterPaymentRequest struct {
	CompanyID string `json:"company_id"`
	Kind      string `json:"kind"`
	// AccountID is the company's own account the money leaves.
	AccountID string  `json:"account_id"`
	Amount    float64 `json:"amount"`
	Currency  string  `json:"currency,omitempty"` // empty: the company's; a bill's is its own
	Date      string  `json:"date,omitempty"`     // YYYY-MM-DD, empty: today
	// BillID is the other company's bill that is paid.
	BillID string `json:"bill_id,omitempty"`
	// PartnerAccountID is where the other company books it: the expense, or the
	// account its money arrives in.
	PartnerAccountID string `json:"partner_account_id,omitempty"`
	Reference        string `json:"reference,omitempty"`
	Notes            string `json:"notes,omitempty"`
	IdempotencyKey   string `json:"idempotency_key"`
}

type VoidSisterPaymentRequest struct {
	PaymentID string `json:"payment_id"`
	Reason    string `json:"reason"`
}

// IntercompanyPayment is a payment between two companies as it is stored.
type IntercompanyPayment struct {
	ID, TenantID, CompanyID, PartnerCompanyID string
	Number, PartnerNumber                     string
	Kind, Status                              string
	Date                                      time.Time
	Amount                                    float64
	Currency                                  string
	AccountID, DueAccountID                   string
	BaseAmount                                float64
	PartnerAccountID, PartnerDueAccountID     string
	PartnerBaseAmount                         float64
	BillID, PartnerPaymentID                  string
	Reference, Notes                          string
	JournalID, PartnerJournalID               string
	VoidJournalID, PartnerVoidJournalID       string
	VoidReason                                string
	VoidedAt                                  *time.Time
	VoidedByID, CreatedByID                   string
	CreatedAt                                 time.Time
}

// SisterPayment is a payment between sister companies as one of them sees it:
// its own number, account and journal. What the other side is called and booked
// is left out for a caller without a role there.
type SisterPayment struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	// Paid: the company at work paid. False: the other one did.
	Paid      bool    `json:"paid"`
	Kind      string  `json:"kind"`
	Status    string  `json:"status"`
	Date      string  `json:"date"`
	Amount    float64 `json:"amount"`
	Currency  string  `json:"currency"`
	JournalID string  `json:"journal_id"`
	Account   string  `json:"account"`
	// BillID and BillNumber are the bill it paid, in the company it belongs to.
	BillID     string `json:"bill_id,omitempty"`
	BillNumber string `json:"bill_number,omitempty"`
	Known      bool   `json:"known"`
	CompanyID  string `json:"company_id,omitempty"`
	Name       string `json:"name,omitempty"`
	Reference  string `json:"reference,omitempty"`
	Notes      string `json:"notes,omitempty"`
	// VoidReason is why it was taken back.
	VoidReason string `json:"void_reason,omitempty"`
	CanVoid    bool   `json:"can_void"`
	// AlreadyRecorded marks the answer to a repeated request.
	AlreadyRecorded bool `json:"already_recorded,omitempty"`
}

type SisterPaymentsRequest struct {
	Page int `json:"page,omitempty"`
}

type SisterPayments struct {
	Items []SisterPayment `json:"items"`
	More  bool            `json:"more"`
}

// SisterPaymentChoicesRequest asks what a payment for a sister company can be
// booked on there.
type SisterPaymentChoicesRequest struct {
	CompanyID string `json:"company_id"`
}

type SisterBillChoice struct {
	ID       string  `json:"id"`
	Number   string  `json:"number"`
	Supplier string  `json:"supplier"`
	DueOn    string  `json:"due_on"`
	Currency string  `json:"currency"`
	Balance  float64 `json:"balance"`
}

type SisterAccountChoice struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type SisterPaymentChoices struct {
	Currency      string                `json:"currency"`
	Bills         []SisterBillChoice    `json:"bills"`
	Expenses      []SisterAccountChoice `json:"expenses"`
	MoneyAccounts []SisterAccountChoice `json:"money_accounts"`
	// OwedByUs is what can be paid back.
	OwedByUs []SisterBalance `json:"owed_by_us"`
}

// IntercompanyLedgerRow (plugincaps.FinanceIntercompanyRow) is what one account of a company holds about a sister
// company: Amount is debit less credit in the company's currency, and
// DocumentAmount, with the same sign, what the documents behind it say in
// theirs (0 for an exchange difference).
type IntercompanyLedgerRow struct {
	PartnerCompanyID, Class, Currency                                string
	AccountID, AccountCode, AccountName, AccountType, AccountSubtype string
	Amount, DocumentAmount                                           float64
}
