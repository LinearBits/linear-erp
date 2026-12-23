package plugincaps

import (
	"context"
)

// ---------------------------------------------------------------------------
// customers.lookup
// ---------------------------------------------------------------------------

// CustomerInfo represents essential customer information for cross-module lookups.
type CustomerInfo struct {
	CustomerID      string  `json:"customer_id"`
	Name            string  `json:"name"`
	Email           string  `json:"email,omitempty"`
	Phone           string  `json:"phone,omitempty"`
	CustomerType    string  `json:"customer_type,omitempty"`
	CustomerGroupID string  `json:"customer_group_id,omitempty"`
	PriceListID     string  `json:"price_list_id,omitempty"`
	AllowCredit     bool    `json:"allow_credit,omitempty"`
	CreditLimit     float64 `json:"credit_limit,omitempty"`
	CreditUsed      float64 `json:"credit_used,omitempty"` // receivable (account_balance)
	// StoreCredit is spendable store credit; it never offsets CreditUsed.
	StoreCredit float64 `json:"store_credit,omitempty"`
	IsActive    bool    `json:"is_active"`
	// MergedInto is the customer this one was joined to, or "".
	MergedInto string `json:"merged_into,omitempty"`
}

// CustomerLookupPort is the customer lookup capability provided by the customers module.
// Other modules use this to query customer information without importing customers directly.
type CustomerLookupPort interface {
	// GetCustomer returns customer information by ID.
	GetCustomer(ctx context.Context, customerID string) (*CustomerInfo, error)
	// GetCustomerByEmail returns customer information by email.
	GetCustomerByEmail(ctx context.Context, email string) (*CustomerInfo, error)
	// SearchCustomers searches for customers by name or identifier.
	SearchCustomers(ctx context.Context, query string, limit int) ([]CustomerInfo, error)
	// ValidateCustomerCredit checks if a customer has available credit for a transaction.
	ValidateCustomerCredit(ctx context.Context, customerID string, amount float64) (bool, error)
	// ListCustomers returns customer records scoped to the request tenant/company.
	ListCustomers(ctx context.Context, limit int) ([]map[string]any, error)
	// CountCustomers returns scoped customer totals for dashboard aggregators.
	CountCustomers(ctx context.Context, tenantID, companyID string) (int64, error)
}

// CustomerCreditPort moves a customer's store credit without importing
// customers.
//
// A customer has two balances that never offset each other:
//   - account_balance: the receivable, recomputed by finance from the
//     customer's open invoices, credit notes and payments (the credit limit
//     applies to it; see FinanceReceivablesPort);
//   - store_credit_balance: store credit the store owes the customer (returns,
//     void restores, deposits); only the store_credit tender spends it.
type CustomerCreditPort interface {
	// IssueStoreCredit adds store credit and records the CustomerTransaction.
	// It is the single entry point for every store-credit issue (return
	// credits, void restores, deposits). Idempotent on (tenant, company,
	// ReferenceType, ReferenceID); joins the caller's transaction.
	IssueStoreCredit(ctx context.Context, req StoreCreditRequest) (*StoreCreditResult, error)
	// RedeemStoreCredit spends store credit (never below zero) and records the
	// CustomerTransaction. Idempotent like IssueStoreCredit.
	RedeemStoreCredit(ctx context.Context, req StoreCreditRequest) (*StoreCreditResult, error)
}

const StoreCreditSaleReferenceType = "store_credit_sale"

// StoreCreditRequest issues or redeems customer store credit.
type StoreCreditRequest struct {
	TenantID        string
	CompanyID       string
	CustomerID      string
	Amount          float64 // positive
	ReferenceType   string  // required idempotency namespace, e.g. "return", "store_credit_sale", "payment"
	ReferenceID     string  // required idempotency key within that namespace
	ReferenceNumber string
	TransactionType string // ledger label; defaults per operation
	PaymentMethod   string
	Notes           string
	PerformedBy     string // defaults to the authenticated user
}

// StoreCreditResult is the outcome of a store-credit issue/redemption.
type StoreCreditResult struct {
	BalanceBefore float64
	BalanceAfter  float64
	TransactionID string
	Idempotent    bool // the reference was already applied; nothing changed
}
