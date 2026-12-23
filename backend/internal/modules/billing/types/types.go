package types

import (
	"context"
	"encoding/json"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// StripeCustomer links a tenant to a Stripe customer account.
type StripeCustomer struct {
	store.BaseModel
	TenantID         string `json:"tenant_id"          db:"tenant_id"`
	StripeCustomerID string `json:"stripe_customer_id" db:"stripe_customer_id"`
	StripeEmail      string `json:"stripe_email"       db:"stripe_email"`
	Name             string `json:"name"               db:"name"`
	Currency         string `json:"currency"           db:"currency"`
	Balance          int64  `json:"balance"            db:"balance"`
	Delinquent       bool   `json:"delinquent"         db:"delinquent"`
	// DefaultPaymentMethodID is the customer's invoice default payment method.
	DefaultPaymentMethodID string          `json:"default_payment_method_id" db:"default_payment_method_id"`
	Metadata               json.RawMessage `json:"metadata"           db:"metadata"`
	EventCreatedAt         *time.Time      `json:"-"                  db:"stripe_event_created_at"`
}

// StripeSubscription represents an active or past Stripe subscription.
type StripeSubscription struct {
	store.BaseModel
	TenantID             string `json:"tenant_id"              db:"tenant_id"`
	StripeCustomerID     string `json:"stripe_customer_id"     db:"stripe_customer_id"`
	StripeSubscriptionID string `json:"stripe_subscription_id" db:"stripe_subscription_id"`
	StripePriceID        string `json:"stripe_price_id"        db:"stripe_price_id"`
	// PlanCode is the platform plan checkout sold (subscription metadata).
	PlanCode           string          `json:"plan_code"              db:"plan_code"`
	Status             string          `json:"status"                 db:"status"`
	Quantity           int32           `json:"quantity"               db:"quantity"`
	CancelAtPeriodEnd  bool            `json:"cancel_at_period_end"   db:"cancel_at_period_end"`
	CurrentPeriodStart *time.Time      `json:"current_period_start"   db:"current_period_start"`
	CurrentPeriodEnd   *time.Time      `json:"current_period_end"     db:"current_period_end"`
	CanceledAt         *time.Time      `json:"canceled_at"            db:"canceled_at"`
	EndedAt            *time.Time      `json:"ended_at"               db:"ended_at"`
	TrialStart         *time.Time      `json:"trial_start"            db:"trial_start"`
	TrialEnd           *time.Time      `json:"trial_end"              db:"trial_end"`
	Metadata           json.RawMessage `json:"metadata"               db:"metadata"`
	// Items lists every subscription item; StripePriceID is the first one's.
	Items []StripeSubscriptionItem `json:"items" db:"items"`
	// EventCreatedAt is the Stripe event time this row was written from; older
	// (out-of-order) events never overwrite a newer state.
	EventCreatedAt *time.Time `json:"-" db:"stripe_event_created_at"`
}

// StripeSubscriptionItem is one price line of a Stripe subscription.
type StripeSubscriptionItem struct {
	ID       string `json:"id,omitempty"`
	PriceID  string `json:"price_id"`
	Quantity int32  `json:"quantity"`
}

// StripeInvoice represents an invoice record synced from Stripe.
type StripeInvoice struct {
	store.BaseModel
	TenantID             string          `json:"tenant_id"              db:"tenant_id"`
	StripeCustomerID     string          `json:"stripe_customer_id"     db:"stripe_customer_id"`
	StripeInvoiceID      string          `json:"stripe_invoice_id"      db:"stripe_invoice_id"`
	StripeSubscriptionID string          `json:"stripe_subscription_id" db:"stripe_subscription_id"`
	Status               string          `json:"status"                 db:"status"`
	Currency             string          `json:"currency"               db:"currency"`
	AmountDue            int64           `json:"amount_due"             db:"amount_due"`
	AmountPaid           int64           `json:"amount_paid"            db:"amount_paid"`
	AmountRemaining      int64           `json:"amount_remaining"       db:"amount_remaining"`
	Subtotal             int64           `json:"subtotal"               db:"subtotal"`
	Tax                  int64           `json:"tax"                    db:"tax"`
	Total                int64           `json:"total"                  db:"total"`
	HostedInvoiceURL     string          `json:"hosted_invoice_url"     db:"hosted_invoice_url"`
	InvoicePDF           string          `json:"invoice_pdf"            db:"invoice_pdf"`
	PeriodStart          *time.Time      `json:"period_start"           db:"period_start"`
	PeriodEnd            *time.Time      `json:"period_end"             db:"period_end"`
	DueDate              *time.Time      `json:"due_date"               db:"due_date"`
	PaidAt               *time.Time      `json:"paid_at"                db:"paid_at"`
	AttemptCount         int32           `json:"attempt_count"          db:"attempt_count"`
	NextPaymentAttempt   *time.Time      `json:"next_payment_attempt"   db:"next_payment_attempt"`
	Metadata             json.RawMessage `json:"metadata"               db:"metadata"`
	EventCreatedAt       *time.Time      `json:"-"                      db:"stripe_event_created_at"`
}

// StripePaymentMethod represents a saved payment method (card, bank, etc.).
type StripePaymentMethod struct {
	store.BaseModel
	TenantID              string `json:"tenant_id"                db:"tenant_id"`
	StripeCustomerID      string `json:"stripe_customer_id"      db:"stripe_customer_id"`
	StripePaymentMethodID string `json:"stripe_payment_method_id" db:"stripe_payment_method_id"`
	Type                  string `json:"type"                    db:"type"`
	CardBrand             string `json:"card_brand"              db:"card_brand"`
	CardLast4             string `json:"card_last4"              db:"card_last4"`
	CardExpMonth          int32  `json:"card_exp_month"          db:"card_exp_month"`
	CardExpYear           int32  `json:"card_exp_year"           db:"card_exp_year"`
	// IsDefault is derived from the customer's invoice default.
	IsDefault      bool            `json:"is_default"`
	Metadata       json.RawMessage `json:"metadata"               db:"metadata"`
	EventCreatedAt *time.Time      `json:"-"                      db:"stripe_event_created_at"`
}

// StripeWebhookEvent is a claimed inbound Stripe event (the idempotency log).
type StripeWebhookEvent struct {
	ID            string
	StripeEventID string
	EventType     string
	APIVersion    string
	TenantID      string
	Payload       json.RawMessage
}

// Plan is a platform plan: what the platform sells to tenants.
type Plan struct {
	Code               string   `json:"code"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	Currency           string   `json:"currency"`
	PriceMonthlyCents  int64    `json:"price_monthly_cents"`
	PriceYearlyCents   int64    `json:"price_yearly_cents"`
	StripePriceMonthly string   `json:"stripe_price_monthly,omitempty"`
	StripePriceYearly  string   `json:"stripe_price_yearly,omitempty"`
	IncludedModules    []string `json:"included_modules"`
	IsActive           bool     `json:"is_active"`
	DisplayOrder       int      `json:"display_order"`
	// How much of a workspace the plan covers (entitlements.PlanLimits); nil is
	// no limit.
	PeopleLimit  *int `json:"people_limit"`
	CompanyLimit *int `json:"company_limit"`
	TillLimit    *int `json:"till_limit"`
}

// BillingCycle is how often a subscription renews.
type BillingCycle string

const (
	CycleMonthly BillingCycle = "monthly"
	CycleYearly  BillingCycle = "yearly"
)

// CheckoutRequest starts a subscription checkout. The URLs are absolute and
// on the caller's origin.
type CheckoutRequest struct {
	PlanCode   string       `json:"plan_code"`
	Cycle      BillingCycle `json:"cycle"`
	SuccessURL string       `json:"success_url"`
	CancelURL  string       `json:"cancel_url"`
}

// Repository defines the data store operations required for Stripe billing.
type Repository interface {
	GetCustomerByTenant(ctx context.Context, tenantID string) (*StripeCustomer, error)
	GetActiveSubscription(ctx context.Context, tenantID string) (*StripeSubscription, error)
	ListInvoices(ctx context.Context, tenantID string, limit, offset int) ([]StripeInvoice, error)
	CountInvoices(ctx context.Context, tenantID string) (int, error)
	ListPaymentMethods(ctx context.Context, tenantID string) ([]StripePaymentMethod, error)
	// ClaimWebhookEvent atomically inserts the event row for processing. claimed is
	// true when this caller won the insert; alreadyProcessed is true when another
	// delivery finished successfully.
	ClaimWebhookEvent(ctx context.Context, evt *StripeWebhookEvent) (claimed, alreadyProcessed bool, err error)
	MarkWebhookProcessed(ctx context.Context, stripeEventID string) error
	// UpsertCustomer writes a customer unless a newer event already did.
	UpsertCustomer(ctx context.Context, c *StripeCustomer) error
	// TenantIDForStripeCustomer maps a Stripe customer id to the tenant that owns
	// it ("" when unknown).
	TenantIDForStripeCustomer(ctx context.Context, stripeCustomerID string) (string, error)
	UpsertSubscription(ctx context.Context, s *StripeSubscription) error
	UpsertInvoice(ctx context.Context, inv *StripeInvoice) error
	// UpsertPaymentMethod writes a payment method unless a newer event already did.
	UpsertPaymentMethod(ctx context.Context, pm *StripePaymentMethod) error
	SoftDeletePaymentMethod(ctx context.Context, tenantID, stripePaymentMethodID string, eventAt *time.Time) error

	// TenantName names the tenant's Stripe customer.
	TenantName(ctx context.Context, tenantID string) (string, error)

	ListPlans(ctx context.Context, activeOnly bool) ([]Plan, error)
	GetPlan(ctx context.Context, code string) (*Plan, error)
	// InsertPlan stores a new plan; false when the code is taken.
	InsertPlan(ctx context.Context, p Plan) (bool, error)
	// UpdatePlan replaces an existing plan; false when no plan has the code.
	UpdatePlan(ctx context.Context, p Plan) (bool, error)
	// UnknownModuleCodes returns the codes that name no module.
	UnknownModuleCodes(ctx context.Context, codes []string) ([]string, error)
	// SyncTenantPlan copies the tenant's newest subscription (plan and status)
	// onto the tenant and enables the plan's modules while it is live.
	SyncTenantPlan(ctx context.Context, tenantID string) error
}
