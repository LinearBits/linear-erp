package types

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type Invoice struct {
	store.BaseModel
	InvoiceNumber  string `json:"invoice_number"         db:"invoice_number"`
	InvoiceType    string `json:"invoice_type"           db:"invoice_type"`
	SaleID         string `json:"sale_id"                db:"sale_id"`
	GoodsReceiptID string `json:"goods_receipt_id"       db:"goods_receipt_id"`
	CustomerID     string `json:"customer_id"            db:"customer_id"`
	CustomerName   string `json:"customer_name"          db:"customer_name"`
	SupplierID     string `json:"supplier_id"            db:"supplier_id"`
	SupplierName   string `json:"supplier_name"          db:"supplier_name"`
	// SalesRepID is the employee who sold it: they earn its commission.
	SalesRepID    string          `json:"sales_rep_id,omitempty" db:"sales_rep_id"`
	Status        string          `json:"status"                 db:"status"`
	PaymentStatus string          `json:"payment_status"         db:"payment_status"`
	PaymentMethod string          `json:"payment_method"         db:"payment_method"`
	Currency      string          `json:"currency"               db:"currency"`
	Subtotal      float64         `json:"subtotal"               db:"subtotal"`
	Tax           float64         `json:"tax"                    db:"tax"`
	Discount      float64         `json:"discount"               db:"discount"`
	Total         float64         `json:"total"                  db:"total"`
	AmountPaid    float64         `json:"amount_paid"            db:"amount_paid"`
	BalanceDue    float64         `json:"balance_due"            db:"balance_due"`
	Items         json.RawMessage `json:"items"                  db:"items"`
	// TaxBreakdown is the per-component multi-rate tax breakdown
	// ([]finance.TaxBreakdownItem) carried over from the originating sale (B-022).
	// It is not a typed DB column — db:"-" routes it into the invoices.raw_payload
	// JSONB under "tax_breakdown", mirroring Sale.TaxBreakdown (B-021). This avoids
	// a schema change while preserving the multi-rate breakdown the single Tax
	// float cannot represent.
	TaxBreakdown json.RawMessage `json:"tax_breakdown,omitempty" db:"-"`
	Tags         []string        `json:"tags"                   db:"tags"`
	Attachments  []string        `json:"attachments"            db:"attachments"`
	Notes        string          `json:"notes"                  db:"notes"`
	VoidedAt     *time.Time      `json:"voided_at,omitempty"    db:"voided_at"`
	VoidedByID   string          `json:"voided_by_id,omitempty" db:"voided_by_id"`
	VoidReason   string          `json:"void_reason,omitempty"  db:"void_reason"`
}

func (inv *Invoice) Validate() error {
	if inv.ID == "" {
		return apperr.Validation("invoice id is required")
	}
	if inv.TenantID == "" {
		return apperr.Validation("invoice tenant_id is required")
	}
	if inv.CompanyID == "" {
		return apperr.Validation("invoice company_id is required")
	}
	if inv.InvoiceNumber == "" {
		return apperr.Validation("invoice number is required")
	}
	if inv.Status == "" {
		return apperr.Validation("invoice status is required")
	}
	if inv.Total < 0 {
		return apperr.Validation("invoice total must not be negative")
	}
	return nil
}

// Payment is the finance AR/AP journal payment (invoice settlement / supplier
// disbursement) and the only payment model.
type Payment struct {
	store.BaseModel
	PaymentType     string     `json:"payment_type"           db:"payment_type"`
	PaymentNumber   string     `json:"payment_number"         db:"payment_number"`
	PaidAt          *time.Time `json:"paid_at,omitempty"      db:"paid_at"`
	ReferenceType   string     `json:"reference_type"         db:"reference_type"`
	ReferenceID     string     `json:"reference_id"           db:"reference_id"`
	ReferenceNumber string     `json:"reference_number"       db:"reference_number"`
	CustomerID      string     `json:"customer_id"            db:"customer_id"`
	SupplierID      string     `json:"supplier_id"            db:"supplier_id"`
	PaymentMethod   string     `json:"payment_method"         db:"payment_method"`
	BankAccount     string     `json:"bank_account"           db:"bank_account"`
	// PaymentAccountID is the chart account the money goes into or comes out
	// of. Empty: the posting account of the payment method.
	PaymentAccountID string `json:"payment_account_id,omitempty" db:"payment_account_id"`
	Direction        string `json:"direction"              db:"direction"`
	Status           string `json:"status"                 db:"status"`
	Currency         string `json:"currency"               db:"currency"`
	// Amount is what the payment settles. WithholdingAmount of it was deducted
	// as tax and did not move as cash.
	Amount            float64    `json:"amount"                 db:"amount"`
	WithholdingTypeID string     `json:"withholding_type_id,omitempty" db:"withholding_type_id"`
	WithholdingRate   float64    `json:"withholding_rate,omitempty"    db:"withholding_rate"`
	WithholdingBase   float64    `json:"withholding_base,omitempty"    db:"withholding_base"`
	WithholdingAmount float64    `json:"withholding_amount,omitempty"  db:"withholding_amount"`
	Tags              []string   `json:"tags"                   db:"tags"`
	Notes             string     `json:"notes"                  db:"notes"`
	VoidedAt          *time.Time `json:"voided_at,omitempty"    db:"voided_at"`
	VoidedByID        string     `json:"voided_by_id,omitempty" db:"voided_by_id"`
	VoidReason        string     `json:"void_reason,omitempty"  db:"void_reason"`
}

type ChartOfAccounts struct {
	store.BaseModel
	AccountCode     string `json:"account_code"      db:"account_code"`
	AccountName     string `json:"account_name"      db:"account_name"`
	AccountType     string `json:"account_type"      db:"account_type"`
	AccountSubtype  string `json:"account_subtype"   db:"account_subtype"`
	ParentAccountID string `json:"parent_account_id" db:"parent_account_id"`
	Currency        string `json:"currency"          db:"currency"`
	TaxCode         string `json:"tax_code"          db:"tax_code"`
	IsActive        bool   `json:"is_active"         db:"is_active"`
	IsSystemAccount bool   `json:"is_system_account" db:"is_system_account"`
	Description     string `json:"description"       db:"description"`
}

type Journal struct {
	store.BaseModel
	JournalNumber   string `json:"journal_number"         db:"journal_number"`
	JournalType     string `json:"journal_type"           db:"journal_type"`
	Status          string `json:"status"                 db:"status"`
	ReferenceType   string `json:"reference_type"         db:"reference_type"`
	ReferenceID     string `json:"reference_id"           db:"reference_id"`
	ReferenceNumber string `json:"reference_number"       db:"reference_number"`
	// DedupeKey is an automatic posting's identity ("invoice:<id>",
	// "payroll-run:<id>"): unique within the company, so a retried posting
	// finds its journal. Manual journals have none. The reference fields are
	// the business link and need not be unique.
	DedupeKey       string          `json:"dedupe_key,omitempty"   db:"dedupe_key"`
	TotalDebit      float64         `json:"total_debit"            db:"total_debit"`
	TotalCredit     float64         `json:"total_credit"           db:"total_credit"`
	Entries         json.RawMessage `json:"entries"                db:"entries"`
	IsAutoGenerated bool            `json:"is_auto_generated"      db:"is_auto_generated"`
	PostedBy        string          `json:"posted_by"              db:"posted_by"`
	JournalDate     *time.Time      `json:"journal_date,omitempty" db:"journal_date"`
	Description     string          `json:"description"            db:"description"`
	Notes           string          `json:"notes"                  db:"notes"`
	VoidedAt        *time.Time      `json:"voided_at,omitempty"    db:"voided_at"`
	VoidedByID      string          `json:"voided_by_id,omitempty" db:"voided_by_id"`
	VoidReason      string          `json:"void_reason,omitempty"  db:"void_reason"`
	// CostSource is where the entry comes from (see plugincaps.CostSource).
	CostSource plugincaps.CostSource `json:"-" db:"-"`
}

// InvoiceAllocation settles part of an invoice or bill with a payment, a
// credit note or a return, on a date. Amount is in the invoice's currency.
type InvoiceAllocation struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	CompanyID   string    `json:"company_id"`
	InvoiceID   string    `json:"invoice_id"`
	SourceType  string    `json:"source_type"`
	SourceID    string    `json:"source_id"`
	Amount      float64   `json:"amount"`
	AllocatedOn time.Time `json:"allocated_on"`
	CreatedBy   string    `json:"created_by,omitempty"`
	// IdempotencyKey is the key of the request that made the allocation: a
	// retry with the same key gets this allocation back.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

// Subledger sides.
const (
	SideReceivable = "receivable"
	SidePayable    = "payable"
)

// OpenItemRow is an open receivable or payable as of a date: an invoice, bill or
// credit note ("invoice") or a payment's unapplied part ("payment"). Amount is
// in base currency, negative for the party's credits.
type OpenItemRow struct {
	Kind    string    `json:"kind"`
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Number  string    `json:"number"`
	PartyID string    `json:"party_id"`
	Date    time.Time `json:"date"`
	DueDate time.Time `json:"due_date"`
	// Amount is the open balance in base currency at the rate it was booked
	// at; ForeignAmount is the same balance in the document's Currency.
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	ForeignAmount float64 `json:"foreign_amount"`
}

// StatementMove is one change of a customer's receivable on a statement, in
// base currency: positive raises what they owe. Kind is invoice, sale (a till
// sale's part left on account), credit_note, payment, return, or one of those
// with _void.
type StatementMove struct {
	Kind   string    `json:"kind"`
	ID     string    `json:"id"`
	Number string    `json:"number"`
	Day    time.Time `json:"day"`
	DueDay time.Time `json:"due_day"`
	Amount float64   `json:"amount"`
}

// Allocation sources.
const (
	AllocationPayment    = "payment"
	AllocationCreditNote = "credit_note"
	AllocationReturn     = "return"
)

// The payment types that settle receivables (money in from a customer) and
// payables (money out to a supplier). Their unapplied part is an open credit
// of the party.
var (
	ReceivablePaymentTypes = []string{"receipt", "customer_settlement"}
	PayablePaymentTypes    = []string{"disbursement"}
)

// TransactionLedger is append-only: do not delete rows. To reverse, post a reversing
// entry and link via reference_type/reference_id. Journal entries follow the same pattern.
type TransactionLedger struct {
	store.BaseModel
	TransactionType string   `json:"transaction_type" db:"transaction_type"`
	ReferenceType   string   `json:"reference_type"   db:"reference_type"`
	ReferenceID     string   `json:"reference_id"     db:"reference_id"`
	ReferenceNumber string   `json:"reference_number" db:"reference_number"`
	AccountID       string   `json:"account_id"       db:"account_id"`
	AccountName     string   `json:"account_name"     db:"account_name"`
	AccountType     string   `json:"account_type"     db:"account_type"`
	CashierID       string   `json:"cashier_id"       db:"cashier_id"`
	RegisterID      string   `json:"register_id"      db:"register_id"`
	CustomerID      string   `json:"customer_id"      db:"customer_id"`
	SupplierID      string   `json:"supplier_id"      db:"supplier_id"`
	Debit           float64  `json:"debit"            db:"debit"`
	Credit          float64  `json:"credit"           db:"credit"`
	Amount          float64  `json:"amount"           db:"amount"`
	Quantity        float64  `json:"quantity"         db:"quantity"`
	Status          string   `json:"status"           db:"status"`
	Tags            []string `json:"tags"             db:"tags"`
	Notes           string   `json:"notes"            db:"notes"`
	CostCenterID    string   `json:"cost_center_id,omitempty" db:"cost_center_id"`
	// CostSource is where the line comes from, until it has a cost center.
	CostSource plugincaps.CostSource `json:"-" db:"-"`
}

type Currency struct {
	store.BaseModel
	Code          string `json:"code"           db:"code"`
	Name          string `json:"name"           db:"name"`
	Symbol        string `json:"symbol"         db:"symbol"`
	DecimalPlaces int32  `json:"decimal_places" db:"decimal_places"`
	IsActive      bool   `json:"is_active"      db:"is_active"`
}

// BankStatementLine is one line of an imported bank statement on a bank or
// cash account: Amount is money in (positive) or out (negative). LedgerID is
// the posted ledger line it is matched to, when reconciled.
type BankStatementLine struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenant_id"`
	CompanyID     string     `json:"company_id"`
	AccountID     string     `json:"account_id"`
	StatementDate time.Time  `json:"statement_date"`
	Description   string     `json:"description"`
	Reference     string     `json:"reference"`
	Amount        float64    `json:"amount"`
	LineHash      string     `json:"-"`
	LedgerID      string     `json:"ledger_id,omitempty"`
	MatchedAt     *time.Time `json:"matched_at,omitempty"`
	MatchedBy     string     `json:"matched_by,omitempty"`
	CreatedBy     string     `json:"-"`
	// Matches are all the ledger lines it is matched to; their amounts add up
	// to Amount. LedgerID is the first.
	Matches []BankStatementMatch `json:"matches,omitempty"`
}

// BankStatementMatch is one ledger line a statement line is matched to.
// Difference marks the line the match itself posted: a fee, interest.
type BankStatementMatch struct {
	LedgerID      string  `json:"ledger_id"`
	JournalID     string  `json:"journal_id"`
	JournalNumber string  `json:"journal_number"`
	Amount        float64 `json:"amount"`
	Difference    bool    `json:"difference,omitempty"`
}

// BankLedgerLine is a posted ledger line on a bank or cash account: Amount is
// its debit less credit (money in positive). MatchedLineID is the statement
// line it is reconciled to, if any.
type BankLedgerLine struct {
	LedgerID      string    `json:"ledger_id"`
	AccountID     string    `json:"account_id"`
	JournalID     string    `json:"journal_id"`
	JournalNumber string    `json:"journal_number"`
	Date          time.Time `json:"date"`
	Description   string    `json:"description"`
	Reference     string    `json:"reference"`
	Amount        float64   `json:"amount"`
	MatchedLineID string    `json:"matched_line_id,omitempty"`
	// DocumentID groups a posting with its reversal. Offset marks an unmatched
	// line that others of its document cancel out (a payment and its void):
	// nothing is expected on the statement for it.
	DocumentID string `json:"-"`
	Offset     bool   `json:"offset,omitempty"`
}

// UnmarshalJSON reads journal_date as the database returns it (a DATE,
// "YYYY-MM-DD") as well as RFC3339; the date is midnight UTC of that day.
func (j *Journal) UnmarshalJSON(b []byte) error {
	type plain Journal
	aux := struct {
		*plain
		JournalDate *string `json:"journal_date"`
	}{plain: (*plain)(j)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	j.JournalDate = nil
	if aux.JournalDate == nil || *aux.JournalDate == "" {
		return nil
	}
	raw := *aux.JournalDate
	if d, err := time.Parse(time.DateOnly, raw); err == nil {
		j.JournalDate = &d
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return fmt.Errorf("journal_date %q: %w", raw, err)
	}
	j.JournalDate = &t
	return nil
}
