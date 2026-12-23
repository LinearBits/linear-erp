package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type Customer struct {
	store.BaseModel
	CustomerNumber   string  `json:"customer_number"   db:"customer_number"`
	FullName         string  `json:"full_name"         db:"full_name"`
	FirstName        string  `json:"first_name"        db:"first_name"`
	LastName         string  `json:"last_name"         db:"last_name"`
	Email            string  `json:"email"             db:"email"`
	Phone            string  `json:"phone"             db:"phone"`
	Mobile           string  `json:"mobile"            db:"mobile"`
	Whatsapp         string  `json:"whatsapp"          db:"whatsapp"`
	Status           string  `json:"status"            db:"status"`
	CustomerType     string  `json:"customer_type"     db:"customer_type"`
	CustomerCategory string  `json:"customer_category" db:"customer_category"`
	Address          string  `json:"address"           db:"address"`
	City             string  `json:"city"              db:"city"`
	State            string  `json:"state"             db:"state"`
	Country          string  `json:"country"           db:"country"`
	PostalCode       string  `json:"postal_code"       db:"postal_code"`
	PaymentTerms     string  `json:"payment_terms"     db:"payment_terms"`
	TaxID            string  `json:"tax_id"            db:"tax_id"`
	TaxExempt        bool    `json:"tax_exempt"        db:"tax_exempt"`
	LoyaltyTier      string  `json:"loyalty_tier"      db:"loyalty_tier"`
	LoyaltyPoints    float64 `json:"loyalty_points"    db:"loyalty_points"`
	TotalOrders      int32   `json:"total_orders"      db:"total_orders"`
	TotalPurchases   float64 `json:"total_purchases"   db:"total_purchases"`
	AccountBalance   float64 `json:"account_balance"   db:"account_balance"` // receivable: what the customer owes
	// StoreCreditBalance is store credit the store owes the customer; only the
	// store_credit tender spends it and it never offsets AccountBalance.
	StoreCreditBalance float64 `json:"store_credit_balance" db:"store_credit_balance"`
	// MergedIntoID is the customer this card was joined to; only a merge sets it.
	MergedIntoID string  `json:"merged_into_id,omitempty" db:"merged_into_id"`
	CreditLimit  float64 `json:"credit_limit"      db:"credit_limit"`
	AllowCredit  bool    `json:"allow_credit"      db:"allow_credit"`
	// RequestedCreditLimit is a credit limit change waiting for approval.
	RequestedCreditLimit *float64 `json:"requested_credit_limit,omitempty" db:"requested_credit_limit"`
	Tags                 []string `json:"tags"              db:"tags"`
	Notes                string   `json:"notes"             db:"notes"`
	CustomerGroupID      string   `json:"customer_group_id" db:"customer_group_id"`
	PriceListID          string   `json:"price_list_id"     db:"price_list_id"`
}

type CustomerTransaction struct {
	store.BaseModel
	CustomerID      string  `json:"customer_id"      db:"customer_id"`
	TransactionType string  `json:"transaction_type" db:"transaction_type"`
	ReferenceType   string  `json:"reference_type"   db:"reference_type"`
	ReferenceID     string  `json:"reference_id"     db:"reference_id"`
	PaymentMethod   string  `json:"payment_method"   db:"payment_method"`
	PerformedBy     string  `json:"performed_by"     db:"performed_by"`
	Amount          float64 `json:"amount"           db:"amount"`
	BalanceAfter    float64 `json:"balance_after"    db:"balance_after"`
	Notes           string  `json:"notes"            db:"notes"`
}

// CustomerInteraction records a single CRM touchpoint between staff and a
// customer, employee, or supplier.
//
// EntityType distinguishes the subject: "customer", "employee", "supplier".
// Supplier interactions reference vendors.
// Channel is the communication medium: "call", "email", "whatsapp", "sms",
// "visit", "meeting", "support", "note", "other".
// Direction is "inbound" (contact initiated), "outbound" (staff initiated), or
// "internal" (staff-to-staff note about the contact).
type CustomerInteraction struct {
	ID         string     `json:"id"                       db:"id"`
	TenantID   string     `json:"tenant_id"                db:"tenant_id"`
	CompanyID  string     `json:"company_id"               db:"company_id"`
	EntityType string     `json:"entity_type"              db:"entity_type"`
	EntityID   string     `json:"entity_id"                db:"entity_id"`
	Channel    string     `json:"channel"                  db:"channel"`
	Direction  string     `json:"direction"                db:"direction"`
	Subject    string     `json:"subject"                  db:"subject"`
	Body       string     `json:"body"                     db:"body"`
	Outcome    string     `json:"outcome"                  db:"outcome"`
	FollowUpAt *time.Time `json:"follow_up_at,omitempty"   db:"follow_up_at"`
	// FollowedUpAt is when somebody did it.
	FollowedUpAt *time.Time `json:"followed_up_at,omitempty" db:"followed_up_at"`
	// What came of a contact about late payment, and the day (YYYY-MM-DD) the
	// customer promised to pay.
	CollectionOutcome  *string    `json:"collection_outcome,omitempty" db:"collection_outcome"`
	PromisedDate       *string    `json:"promised_date,omitempty"  db:"promised_date"`
	PerformedBy        string     `json:"performed_by"             db:"performed_by"`
	PerformedByName    string     `json:"performed_by_name"        db:"performed_by_name"`
	SharedWithCustomer bool       `json:"shared_with_customer"     db:"shared_with_customer"`
	Metadata           any        `json:"metadata,omitempty"       db:"metadata"`
	CreatedAt          time.Time  `json:"created_at"               db:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"               db:"updated_at"`
	DeletedAt          *time.Time `json:"deleted_at,omitempty"     db:"deleted_at"`
	CreatedByID        string     `json:"created_by_id,omitempty"  db:"created_by_id"`
	CreatedBy          string     `json:"created_by,omitempty"     db:"created_by"`
	IsSample           bool       `json:"is_sample"                db:"is_sample"`
	Version            int64      `json:"version,omitempty"        db:"version"`
	Archived           bool       `json:"archived"                 db:"archived"`
	ArchivedAt         *time.Time `json:"archived_at,omitempty"    db:"archived_at"`
	ArchivedByID       string     `json:"archived_by_id,omitempty" db:"archived_by_id"`
	ArchiveReason      string     `json:"archive_reason,omitempty" db:"archive_reason"`
}
