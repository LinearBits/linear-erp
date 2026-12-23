package plugincaps

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// ---------------------------------------------------------------------------
// finance.documents
// ---------------------------------------------------------------------------

// CapFinanceDocuments is the finance module's read side over its documents
// (invoices and payments) for other suites: dashboard figures, POS drawer
// totals, the bill of a goods receipt and the invoices of a subscription.
const CapFinanceDocuments = "finance.documents"

// TenderRevenue is the money taken through one payment method (each tender
// of a split payment separately) and refunded through it.
type TenderRevenue struct {
	Method   string  `json:"method"`
	Taken    float64 `json:"taken"`
	Refunded float64 `json:"refunded"`
	Net      float64 `json:"net"`
}

// OpenInvoiceSummary is the issued sales invoices with money still owed.
type OpenInvoiceSummary struct {
	Count   int64   `json:"count"`
	Amount  float64 `json:"amount"`
	Overdue int64   `json:"overdue"`
}

// SalePaymentSummary is what finance recorded against one sale (its
// sale_payment rows), exact to the stored decimals.
type SalePaymentSummary struct {
	// Recorded counts the sale's sale_payment rows that are not deleted,
	// whatever their status.
	Recorded int64
	// CashIn is the completed inbound cash tenders (cash or cash_payment,
	// case, spaces and dashes aside).
	CashIn decimal.Decimal
	// TendersIn is the completed inbound tenders per payment method as
	// stored; a method appears when at least one such tender used it.
	TendersIn map[string]decimal.Decimal
}

// SubscriptionInvoiceRef names a subscription that has an open invoice.
type SubscriptionInvoiceRef struct {
	TenantID       string
	CompanyID      string
	SubscriptionID string
}

// FinanceDocumentsPort is provided by the finance module (owner of invoices
// and payments). Methods run on the transaction carried by ctx, when there is
// one.
type FinanceDocumentsPort interface {
	// TenderRevenue is the money taken per payment method by the sale
	// payments of saleIDs, net of the refunds paid out for returnIDs through
	// that method, best net first.
	TenderRevenue(ctx context.Context, tenantID, companyID string, saleIDs, returnIDs []string) ([]TenderRevenue, error)
	// OpenSalesInvoices counts the company's issued sales invoices with money
	// still owed, the amount owed in base currency and how many are past due.
	OpenSalesInvoices(ctx context.Context, tenantID, companyID string, scope RowScope) (OpenInvoiceSummary, error)
	// RecentSalesInvoices is the company's latest issued sales invoices that
	// belong to no sale, newest first, at most limit, totals in base currency.
	RecentSalesInvoices(ctx context.Context, tenantID, companyID string, scope RowScope, limit int) ([]RecentDocument, error)
	// InvoicedByCustomer sums, per customer, the company's issued sales
	// invoices that belong to no sale, dated in the window, less the credit
	// notes for them, in base currency. Opening balances are left out: they
	// were sold in an earlier system.
	InvoicedByCustomer(ctx context.Context, w SalesWindow) ([]CustomerPurchases, error)
	// SalePaymentSummaries summarises the sale payments of each of saleIDs;
	// a sale without any is left out.
	SalePaymentSummaries(ctx context.Context, tenantID, companyID string, saleIDs []string) (map[string]SalePaymentSummary, error)
	// SessionPayments is what a cashier session took besides its sales, less
	// what it gave back, per payment method: deposits, payments on account and
	// money put on a customer's credit. opened is when the session began.
	SessionPayments(ctx context.Context, tenantID, companyID, sessionID string, opened time.Time) (map[string]decimal.Decimal, error)
	// ReceiptBillID returns billID when it is the live bill of goods receipt
	// receiptID in the company, "" otherwise.
	ReceiptBillID(ctx context.Context, tenantID, companyID, billID, receiptID string) (string, error)
	// SubscriptionsWithOpenInvoicesDueBefore lists, across tenants, the
	// subscriptions with an open invoice (sent, partially paid or overdue)
	// due before the instant. ctx must allow the cross-tenant read.
	SubscriptionsWithOpenInvoicesDueBefore(ctx context.Context, before time.Time) ([]SubscriptionInvoiceRef, error)
	// SubscriptionHasOverdueInvoice reports whether an open invoice of the
	// subscription is due on a calendar day before cutoff. A due date stored
	// as a UTC midnight that is not a midnight in timezone is read as that
	// UTC day; any other due instant as its day in timezone.
	SubscriptionHasOverdueInvoice(ctx context.Context, tenantID, companyID, subscriptionID string, cutoff time.Time, timezone string) (bool, error)
	// InvoicesListItem reports whether a live invoice or credit note of the
	// company, whatever its status, has a line naming the product itemID, or
	// the variant itemID when variant is set.
	InvoicesListItem(ctx context.Context, tenantID, companyID, itemID string, variant bool) (bool, error)
}

// SubscriptionOverdueSummary summarizes open overdue invoices for dunning rules.
type SubscriptionOverdueSummary struct {
	HasOverdue    bool
	OverdueCount  int
	OldestDueDate *time.Time
}

// SubscriptionOverdueSummaryPort is optionally implemented by FinanceDocumentsPort
// providers to supply the real overdue invoice count and oldest due date.
type SubscriptionOverdueSummaryPort interface {
	SubscriptionOverdueSummary(ctx context.Context, tenantID, companyID, subscriptionID string, cutoff time.Time, timezone string) (SubscriptionOverdueSummary, error)
}
