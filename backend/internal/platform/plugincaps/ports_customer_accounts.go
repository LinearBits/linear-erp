package plugincaps

import (
	"context"
	"time"
)

// Customer record capabilities used outside the CRM suite: the public store
// signup checks a customer email, loyalty keeps the points copy on the
// customer row in step with the loyalty account, finance logs what a customer
// said about a late payment, and invoices, statements and reminders go to the
// people who get a customer's invoices.
const (
	CapCustomerSignup        = "customers.signup"
	CapCustomerLoyaltyMirror = "customers.loyalty_mirror"
	CapCollectionContacts    = "customers.collection_contacts"
	CapInvoiceContacts       = "customers.invoice_contacts"
)

// CustomerSignupPort is provided by customers.
type CustomerSignupPort interface {
	// CustomerEmailTaken reports whether a live customer of the company
	// already has email (compared lower-cased; email is lower-case).
	CustomerEmailTaken(ctx context.Context, tenantID, companyID, email string) (bool, error)
}

// CustomerLoyaltyBalance is a loyalty account's totals, copied onto its
// customer (customers.loyalty_points, total_points_earned,
// total_points_redeemed) for customer screens and the POS.
type CustomerLoyaltyBalance struct {
	TenantID      string
	CompanyID     string
	CustomerID    string
	TotalPoints   float64
	TotalEarned   float64
	TotalRedeemed float64
	Tier          string
}

// CustomerLoyaltyMirrorPort is provided by customers.
type CustomerLoyaltyMirrorPort interface {
	// MirrorLoyaltyBalance writes the totals onto the customer. Call it in
	// the transaction that changed the account.
	MirrorLoyaltyBalance(ctx context.Context, balance CustomerLoyaltyBalance) error
}

// What came of a contact about late payment.
const (
	CollectionPromised = "promised"
	CollectionDisputed = "disputed"
	CollectionNoAnswer = "no_answer"
	CollectionOther    = "other"
)

// CollectionContact is one call or message about late payment in a customer's
// log. PromisedDate (YYYY-MM-DD) is set when the customer promised to pay.
type CollectionContact struct {
	CustomerID   string    `json:"customer_id"`
	Channel      string    `json:"channel"`
	Outcome      string    `json:"outcome"`
	PromisedDate string    `json:"promised_date,omitempty"`
	Note         string    `json:"note,omitempty"`
	By           string    `json:"by,omitempty"`
	At           time.Time `json:"at"`
}

// CollectionContactsPort is provided by customers.
type CollectionContactsPort interface {
	// LogCollectionContact adds a contact to the customer's log, signed with
	// the user in ctx. The caller checks who may log one.
	LogCollectionContact(ctx context.Context, contact CollectionContact) error
	// CollectionContacts lists up to perCustomer contacts of each customer,
	// newest first.
	CollectionContacts(ctx context.Context, tenantID, companyID string, customerIDs []string, perCustomer int) ([]CollectionContact, error)
}

// InvoiceContactsPort is provided by customers.
type InvoiceContactsPort interface {
	// InvoiceContacts are the addresses of the people at the customer who are
	// sent its invoices, oldest first; none when nobody was chosen.
	InvoiceContacts(ctx context.Context, customerID string) ([]string, error)
}
