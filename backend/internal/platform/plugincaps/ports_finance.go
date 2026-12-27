package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// finance.exchange
// ---------------------------------------------------------------------------

// CurrencyExchangePort is the currency-conversion capability required by the POS
// session end-of-day reconciliation. Provided by the finance plugin.
type CurrencyExchangePort interface {
	// Convert converts an amount from one ISO 4217 currency to another.
	// Returns the original amount unchanged when from == to.
	Convert(ctx context.Context, amount float64, from, to string) (float64, error)
	// GetRate returns the stored exchange rate for a currency pair.
	GetRate(ctx context.Context, from, to string) (float64, error)
}

// FinanceLedgerAggregateRow is one account's debit/credit totals for reporting.
type FinanceLedgerAggregateRow struct {
	AccountID      string  `json:"account_id"`
	AccountCode    string  `json:"account_code"`
	AccountName    string  `json:"account_name"`
	AccountType    string  `json:"account_type"`
	AccountSubtype string  `json:"account_subtype"`
	Debit          float64 `json:"debit"`
	Credit         float64 `json:"credit"`
}

// Classes of what a company's books hold about a sister company, each set
// against the other company's class named beside it.
const (
	IntercompanyReceivable = "receivable" // payable
	IntercompanyPayable    = "payable"
	IntercompanySales      = "sales" // purchases
	IntercompanyPurchases  = "purchases"
	IntercompanyDueFrom    = "due_from" // due_to
	IntercompanyDueTo      = "due_to"
)

// FinanceIntercompanyRow is what one account of a company holds about another
// company of the workspace: Amount is debit less credit in the company's
// currency, and DocumentAmount, with the same sign, what the documents behind
// it say in Currency.
type FinanceIntercompanyRow struct {
	PartnerCompanyID string
	Class            string
	Currency         string
	Account          FinanceLedgerAggregateRow // without its amounts
	Amount           float64
	DocumentAmount   float64
}

// FinanceCostCenter is a branch, department or project the ledger is split by.
type FinanceCostCenter struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	ParentID string `json:"parent_id,omitempty"`
	Active   bool   `json:"active"`
}

// FinanceCostCenterLedgerRow is one account's totals in one cost center ("" is
// unassigned).
type FinanceCostCenterLedgerRow struct {
	FinanceLedgerAggregateRow
	CostCenterID string `json:"cost_center_id"`
}

// FinanceLedgerSourceRow is one account's debit/credit totals from one kind
// of source document: the journal's reference type ("sale", "return", ...),
// or for an invoice journal the invoice's type ("sales", "credit_note",
// "purchase", "purchase_credit_note").
type FinanceLedgerSourceRow struct {
	AccountID string  `json:"account_id"`
	Source    string  `json:"source"`
	Debit     float64 `json:"debit"`
	Credit    float64 `json:"credit"`
	// Cost is, for expenses, what else their journals charged beside these
	// lines: the net cost the tax on their receipts was paid on.
	Cost float64 `json:"cost,omitempty"`
}

// FinanceInvoiceInfo is a lightweight invoice record for cross-module reads.
type FinanceInvoiceInfo struct {
	InvoiceID  string  `json:"invoice_id"`
	Total      float64 `json:"total"`
	SupplierID string  `json:"supplier_id,omitempty"`
	CustomerID string  `json:"customer_id,omitempty"`
	Status     string  `json:"status,omitempty"`
}

// FinanceOpenItem is an open receivable or payable as of a date: an invoice,
// bill or credit note (Kind "invoice") or a payment's unapplied part (Kind
// "payment"). Amount is in base currency, negative for the party's credits.
type FinanceOpenItem struct {
	Kind    string    `json:"kind"`
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Number  string    `json:"number"`
	PartyID string    `json:"party_id"`
	Date    time.Time `json:"date"`
	DueDate time.Time `json:"due_date"`
	// Amount is in base currency at the booked rate; ForeignAmount is the
	// same balance in the document's Currency.
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	ForeignAmount float64 `json:"foreign_amount"`
}

// CollectionNotice is a reminder emailed to a customer about late payment.
type CollectionNotice struct {
	Stage     string    `json:"stage"`
	Automatic bool      `json:"automatic"`
	At        time.Time `json:"at"`
}

// CollectionActivity is the last reminder sent to a customer and the last
// contact with them about late payment.
type CollectionActivity struct {
	Notice  *CollectionNotice
	Contact *CollectionContact
}

// Subledger sides for OpenItems.
const (
	SubledgerReceivable = "receivable"
	SubledgerPayable    = "payable"
)

// FinanceLookupPort exposes finance read models without importing the finance module.
type FinanceLookupPort interface {
	// GetCurrency returns a currency record by ID scoped to the request tenant/company.
	GetCurrency(ctx context.Context, currencyID string) (map[string]any, error)
	// GetBaseCurrency returns the company base currency (companies.currency).
	GetBaseCurrency(ctx context.Context, companyID string) (string, error)
	// GetInvoice returns invoice details for reconciliation and reporting.
	GetInvoice(ctx context.Context, invoiceID string) (*FinanceInvoiceInfo, error)
	// CountInvoices returns scoped invoice totals for dashboard aggregators.
	CountInvoices(ctx context.Context, tenantID, companyID string) (int64, error)
	// AggregateLedgers returns SUM(debit)/SUM(credit) per account for financial reports.
	AggregateLedgers(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]FinanceLedgerAggregateRow, error)
	// IntercompanyLedger is what the posted lines AggregateLedgers sums hold
	// about the company's sister companies.
	IntercompanyLedger(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]FinanceIntercompanyRow, error)
	// AggregateLedgersByCostCenter is AggregateLedgers split by cost center;
	// per account the rows total what AggregateLedgers reports.
	AggregateLedgersByCostCenter(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]FinanceCostCenterLedgerRow, error)
	// CostCenters lists the company's cost centers, those no longer used among
	// them as inactive.
	CostCenters(ctx context.Context, tenantID, companyID string) ([]FinanceCostCenter, error)
	// AggregateLedgerSources sums the given accounts' posted lines over the
	// window per account and source document kind; per account they total
	// what AggregateLedgers reports.
	AggregateLedgerSources(ctx context.Context, tenantID, companyID, dateFrom, dateTo string, accountIDs []string) ([]FinanceLedgerSourceRow, error)
	// OpenItems lists the receivable or payable open items as of asOf.
	OpenItems(ctx context.Context, tenantID, companyID, side string, asOf time.Time) ([]FinanceOpenItem, error)
	// CollectionActivity returns, by customer, the last reminder and contact
	// about late payment.
	CollectionActivity(ctx context.Context, tenantID, companyID string, customerIDs []string) (map[string]CollectionActivity, error)
	// PostingAccounts returns the company's posting profile: posting symbol
	// ("sales_tax_payable", "input_tax", ...) to account id, set symbols only.
	PostingAccounts(ctx context.Context, tenantID, companyID string) (map[string]string, error)
	// ExchangeRateOn returns what one unit of from is worth in to under the
	// company's rates in force on day, and the day that rate is from; found is
	// false when it has none.
	ExchangeRateOn(ctx context.Context, tenantID, companyID, from, to string, day time.Time) (rate float64, rateDay time.Time, found bool, err error)
	// ListCurrencies returns scoped currency rows for validation and display.
	ListCurrencies(ctx context.Context, filters map[string]any, limit int) ([]map[string]any, error)
}

// ---------------------------------------------------------------------------
// finance.post
// ---------------------------------------------------------------------------

// JournalLine represents a single debit/credit line in a journal entry.
type JournalLine struct {
	EntryID     string  `json:"entry_id" db:"entry_id"`
	AccountID   string  `json:"account_id" db:"account_id"`
	Debit       float64 `json:"debit" db:"debit"`
	Credit      float64 `json:"credit" db:"credit"`
	Description string  `json:"description" db:"description"`
	// CostSource overrides the entry's for this line.
	CostSource CostSource `json:"cost_source,omitzero"`
}

// JournalEntryRequest is a request to post a journal entry to the general ledger.
type JournalEntryRequest struct {
	CompanyID   string        // required: identifies the company/chart
	Date        time.Time     // posting date; now when zero
	Description string        // optional: entry description
	Lines       []JournalLine // required: at least one debit, one credit
	// DedupeKey is required: the posting's identity within the company
	// ("payroll-run:<id>"). A retry with the same key answers with the
	// journal already posted for it.
	DedupeKey string
	// ReferenceType and ReferenceID link the journal to the business
	// document it posts ("payroll_run", "<id>"); several journals may share
	// one. ReferenceNumber is the document's number for display.
	ReferenceType   string
	ReferenceID     string
	ReferenceNumber string
	JournalType     string // optional: "sale", "payment", "depreciation"...
	// CostSource is where the entry comes from, which decides the cost center
	// its lines are booked to.
	CostSource CostSource `json:",omitzero"`
}

// JournalPostResult is the outcome of a journal posting attempt.
type JournalPostResult struct {
	EntryID          string   // returned on success: the posted entry ID
	Posted           bool     // whether posting succeeded
	ValidationErrors []string // if Posted=false, reason(s) why
	// Deferred: finance is not built or is off for the tenant, so the request
	// went on the outbox in the caller's transaction (journalpost.DeferringPost).
	// Posted is true and EntryID empty; finance posts it, under the same dedupe
	// key, once it can.
	Deferred bool
}

// FinancePostPort is the journal-entry posting capability. Provided by the finance
// plugin. Consumers (e.g., sales, POS) use this to record transactions in the GL.
type FinancePostPort interface {
	// PostJournalEntry posts a balanced journal entry. Fails if lines don't balance
	// or if validation errors occur (returns them in the result, not as an error).
	PostJournalEntry(ctx context.Context, req JournalEntryRequest) (JournalPostResult, error)
	// GetAccount optionally queries the chart of accounts. Used for validation.
	GetAccount(ctx context.Context, companyID, code string) (map[string]any, error)
	// BaseCurrencyRate is the dated rate a foreign-currency document is valued at.
	BaseCurrencyRater
}

// ---------------------------------------------------------------------------
// finance.receivables
// ---------------------------------------------------------------------------

// FinanceInvoiceAllocation is part of an invoice settled by a payment or a
// return.
type FinanceInvoiceAllocation struct {
	InvoiceID  string  `json:"invoice_id"`
	Amount     float64 `json:"amount"`
	BalanceDue float64 `json:"balance_due"`
	SaleID     string  `json:"sale_id,omitempty"` // a POS sale's invoice
}

// FinanceReceivablesPort is the customer receivables subledger, provided by
// the finance plugin. Every method runs in the caller's transaction.
type FinanceReceivablesPort interface {
	// AllocatePaymentToOpenInvoices applies a customer payment to the
	// customer's open invoices, oldest due first; the rest stays unapplied (a
	// credit on the customer's account).
	AllocatePaymentToOpenInvoices(ctx context.Context, paymentID string) ([]FinanceInvoiceAllocation, float64, error)
	// CreditReturnToAccount takes a return refunded to the customer's account
	// off what they owe: the sale's invoice first, then their other open
	// invoices in the return's currency, oldest first. It returns the balance
	// after and refuses an amount that cannot be settled in that currency.
	CreditReturnToAccount(ctx context.Context, customerID, invoiceID, returnID, currency string, amount float64) (float64, error)
	// RefreshCustomerBalance recomputes the customer's receivable; with
	// enforceCreditLimit a balance above the credit limit is refused.
	RefreshCustomerBalance(ctx context.Context, customerID string, enforceCreditLimit bool) (float64, error)
	// CustomerStatement is the customer's account from one day to another
	// (YYYY-MM-DD, inclusive; the last 90 days to today when empty).
	CustomerStatement(ctx context.Context, customerID, from, to string) (*FinanceCustomerStatement, error)
}

// FinanceStatementLine is one movement on a customer statement, in base
// currency, with the balance after it.
type FinanceStatementLine struct {
	Date        string  `json:"date"`
	Kind        string  `json:"kind"`
	ID          string  `json:"id,omitempty"`
	Number      string  `json:"number"`
	Description string  `json:"description"`
	DueDate     string  `json:"due_date,omitempty"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
	Balance     float64 `json:"balance"`
}

// FinanceStatementAging is what the customer owes at the statement's end,
// by days past due.
type FinanceStatementAging struct {
	Current    float64 `json:"current"`
	Days1To30  float64 `json:"days_1_30"`
	Days31To60 float64 `json:"days_31_60"`
	Days61To90 float64 `json:"days_61_90"`
	Over90     float64 `json:"over_90"`
}

// FinanceCustomerStatement is a customer's account over a period: the
// balance brought forward, each invoice, credit note, receipt and return
// credit with the running balance, and the closing balance aged.
type FinanceCustomerStatement struct {
	CustomerID     string                 `json:"customer_id"`
	CustomerName   string                 `json:"customer_name"`
	CustomerEmail  string                 `json:"customer_email,omitempty"`
	CompanyName    string                 `json:"company_name"`
	Currency       string                 `json:"currency"`
	Decimals       int                    `json:"decimals"`
	From           string                 `json:"from"`
	To             string                 `json:"to"`
	OpeningBalance float64                `json:"opening_balance"`
	TotalDebit     float64                `json:"total_debit"`
	TotalCredit    float64                `json:"total_credit"`
	ClosingBalance float64                `json:"closing_balance"`
	Lines          []FinanceStatementLine `json:"lines"`
	Aging          FinanceStatementAging  `json:"aging"`
}

// ---------------------------------------------------------------------------
// finance.tax
// ---------------------------------------------------------------------------

// TaxBreakdownItem represents a single tax component in a transaction breakdown.
type TaxBreakdownItem struct {
	TaxID      string  `json:"tax_id"`
	TaxName    string  `json:"tax_name"`
	Rate       float64 `json:"rate"`
	Amount     float64 `json:"amount"`
	IsCompound bool    `json:"is_compound"`
}

// TaxCalculationPort is the tax module's engine, the one place sale and
// document tax is computed and recorded.
type TaxCalculationPort interface {
	// LineTaxes is the company's tax on each line: a product rate of its own,
	// else the rate the company's own tax.determine_rate rule sets for its tax
	// category, else the active rules of the company's default tax zone that
	// apply to that category (general rules and the category's rules, in
	// priority order, a compound rule levied on the net plus the tax before it).
	// The tax is added on top of a line's net, or backed out of it when the
	// line's price includes tax.
	LineTaxes(ctx context.Context, lines []LineTaxInput) ([]LineTax, error)

	// PastLineTaxes is LineTaxes at each set of rates the company charged
	// between since and until and no longer charges, the latest first. While a
	// tax.determine_rate rule of its own is live, the zone's rates without it
	// count as such: a till may not have heard of the rule.
	PastLineTaxes(ctx context.Context, lines []LineTaxInput, since, until time.Time) ([]PastLineTaxes, error)

	// TaxRates is the effective rate a line pays at the till with no rate of
	// its own: the default for a product without a tax category, and one per
	// category that has rules of its own, or that a product has while a
	// tax.determine_rate rule of the company's own is live. The POS taxes its
	// cart lines with it.
	TaxRates(ctx context.Context) (TaxRateTable, error)

	// EvaluateDocumentLines taxes a document's items (amount, product_category)
	// with LineTaxes; the workflow tax nodes call it.
	EvaluateDocumentLines(ctx context.Context, input map[string]any) (map[string]any, error)

	// FinalizeDocumentTax applies document policy (zero tax, shipping) to the
	// evaluated lines and records the tax when the input names the document.
	FinalizeDocumentTax(ctx context.Context, input map[string]any) (map[string]any, error)

	// PersistTaxEntriesForOrder creates one "applied" TaxEntry per tax_rule_id for a
	// document, summing its lines' tax_amount (negative for a return). Lines missing
	// either field are skipped; it is idempotent per (entity, rule) and joins the
	// caller's transaction when ctx carries one.
	PersistTaxEntriesForOrder(ctx context.Context, entityType, entityID string, lines []map[string]any) error

	// VoidTaxEntriesForEntity voids every applied TaxEntry of a document (e.g. a
	// voided sale), joining the caller's transaction when ctx carries one.
	VoidTaxEntriesForEntity(ctx context.Context, entityType, entityID, reason string) error
}

// PastLineTaxes is the tax on each line at rates that were in force from From
// to Until.
type PastLineTaxes struct {
	From, Until time.Time
	Lines       []LineTax
}

// LineTaxInput is one priced line: its net after discounts and the product's
// tax settings.
type LineTaxInput struct {
	Net float64
	// PriceIncludesTax says Net already includes the tax, which is backed out
	// of it instead of added on top.
	PriceIncludesTax bool
	// TaxRate is the product's own rate in percent (nil: the company's rules
	// apply); 0 makes the product zero-rated.
	TaxRate *float64
	// TaxCategory selects category rules; TaxCategoryExempt means no tax.
	TaxCategory string
	// Channel, CountryCode and StateCode are where the line is sold or bought,
	// for a tax.determine_rate rule of the company's own. Empty is the till, in
	// the place of the company's default tax zone.
	Channel, CountryCode, StateCode string
	// Shipping marks a delivery charge: such a rule may leave it untaxed, and
	// goes before the TaxRate its document states.
	Shipping bool
}

// The channels a tax.determine_rate rule tells apart: the till, sales
// documents (quotations, orders, invoices) and what the company buys (purchase
// orders, supplier bills).
const (
	TaxChannelTill     = "pos"
	TaxChannelSales    = "sales"
	TaxChannelPurchase = "purchase"
)

// TaxCategoryExempt is the tax category of products that are never taxed.
const TaxCategoryExempt = "exempt"

// LineTax is a line's tax (unrounded), split per rule: Net × Rate / 100, or
// Net × Rate / (100 + Rate) when the price includes tax.
type LineTax struct {
	Tax   float64
	Rate  float64
	Rules []LineTaxRule
}

// LineTaxRule is one rule's part of a line's tax. A product rate is booked
// against the one active rule with that rate, or against no rule.
type LineTaxRule struct {
	RuleID string
	Name   string
	Rate   float64
	Tax    float64
}

// TaxRateTable is the effective rate by tax category ("" is the default).
type TaxRateTable struct {
	DefaultRate   float64
	CategoryRates map[string]float64
	// HasDefaultZone is false when the company has no default tax zone: its
	// sales are then taxed only at products' own rates.
	HasDefaultZone bool
}
