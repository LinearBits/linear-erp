// Package onlinepay lets a company's customers pay it online. The company
// connects its own account with a payment provider, the customer pays on the
// provider's own page, and the money goes straight to the company: this
// server never sees a card and never holds the money.
//
// A payment is started for a purpose ("invoice") and a record of it. What a
// paid one means for that record is its Settler's business, so a second
// purpose is a second Settler and a second provider is a second Provider,
// and neither changes who calls this package.
package onlinepay

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

// Egress sends a request out (pluginkit.EgressPort).
type Egress interface {
	Do(ctx context.Context, req *http.Request) (*http.Response, error)
}

var (
	// ErrKeyRefused is the provider not knowing the key.
	ErrKeyRefused = errors.New("onlinepay: the provider refused the key")
	// ErrKeyPermission is a key that works and may not do what is needed.
	ErrKeyPermission = errors.New("onlinepay: the key may not do this")
	// ErrSignature is a webhook that was not signed with the company's secret,
	// or was signed too long ago.
	ErrSignature = errors.New("onlinepay: the webhook signature does not match")
	// ErrBusy is the provider still working on the same request.
	ErrBusy = errors.New("onlinepay: the provider is still working on this")
	// ErrAlreadyRefunded is a refund of a payment that went back in full before.
	ErrAlreadyRefunded = errors.New("onlinepay: the payment was refunded before")
)

// NotChargeable is an amount the provider cannot charge as it stands.
type NotChargeable struct{ Why string }

func (e *NotChargeable) Error() string { return "onlinepay: " + e.Why }

// ProviderError is the provider's refusal of a request, in its own words.
// Message is for the company's staff, never for its customers.
type ProviderError struct {
	Status  int
	Code    string
	Message string
}

func (e *ProviderError) Error() string {
	return "onlinepay: the provider answered " + http.StatusText(e.Status) + ": " + e.Message
}

// refundNotMade is a provider's answer that the refund itself came to nothing.
func refundNotMade(state string) error {
	return &ProviderError{Status: http.StatusPaymentRequired, Code: "refund_" + state, Message: "the refund came to nothing (" + state + ")"}
}

// CheckoutState is where a payment on the provider's page stands.
type CheckoutState string

const (
	// CheckoutOpen can still be paid.
	CheckoutOpen CheckoutState = "open"
	// CheckoutPaid is money taken.
	CheckoutPaid CheckoutState = "paid"
	// CheckoutProcessing was completed with a method that settles later.
	CheckoutProcessing CheckoutState = "processing"
	// CheckoutExpired ended unpaid.
	CheckoutExpired CheckoutState = "expired"
	// CheckoutFailed is a later-settling method that did not settle.
	CheckoutFailed CheckoutState = "failed"
)

// CheckoutRequest asks for a page to pay one amount on.
type CheckoutRequest struct {
	// Key makes the same request again return the same page.
	Key string
	// AmountMinor is the amount as Minor wrote it.
	AmountMinor int64
	Currency    string
	// Description is what the payer reads beside the amount.
	Description string
	SuccessURL  string
	CancelURL   string
	ExpiresAt   time.Time
	// ExpiresIn carries the relative lifetime derived from the service clock so
	// duration-based providers (for example Revolut) stay deterministic in tests.
	ExpiresIn time.Duration
}

// Checkout is a page to pay on, at the provider.
type Checkout struct {
	ID    string
	URL   string
	State CheckoutState
	// Reference is the Key the page was asked for with.
	Reference string
	// PaymentID names the money once there is some: refunds refer to it.
	PaymentID   string
	AmountMinor int64
	Currency    string
	// FeeMinor and FeeCurrency carry the provider processing fee when available.
	FeeMinor    int64
	FeeCurrency string
	ExpiresAt   time.Time
}

// EventKind is what a webhook is about.
type EventKind string

const (
	// EventCheckout carries the Checkout that changed.
	EventCheckout EventKind = "checkout"
	// EventRefund carries the payment and all that was refunded of it so far.
	EventRefund EventKind = "refund"
	// EventRefundFailed carries a previously accepted refund that failed or was canceled asynchronously.
	EventRefundFailed EventKind = "refund_failed"
	// EventOther is a message this package has no use for.
	EventOther EventKind = "other"
)

// Event is a verified webhook.
type Event struct {
	ID       string
	Type     string
	Kind     EventKind
	Checkout *Checkout
	// NeedsHydrate asks Service.Webhook to fetch authoritative Checkout details
	// from Provider.Checkout after signature verification (used by providers
	// whose webhook payloads carry only the checkout id and event type).
	NeedsHydrate bool
	// PaymentID, RefundedMinor and Currency are a refund's.
	PaymentID     string
	RefundID      string
	RefundedMinor int64
	Currency      string
	FailureReason string
}

// ProviderInfo describes a registered payment provider for settings screens.
type ProviderInfo struct {
	Name          string   `json:"name"`
	Title         string   `json:"title"`
	WebhookEvents []string `json:"webhook_events"`
}

// KeyInfo is what a secret key says about itself.
type KeyInfo struct {
	// Live is false for a key of the provider's test mode.
	Live bool
	// ModeUnknown is true for a good key that does not say whether it is a test
	// key; the company then has to.
	ModeUnknown bool
}

// modeKeeper is a provider whose keys may not say their mode. KeyWithMode is
// the key as it is stored and handed back to the provider.
type modeKeeper interface {
	KeyWithMode(secretKey string, live bool) string
}

// RefundRequest gives money of a payment back. AmountMinor 0 is all of it.
type RefundRequest struct {
	Key         string
	PaymentID   string
	AmountMinor int64
	Currency    string
}

// Refund is a refund the provider took.
type Refund struct {
	ID          string
	AmountMinor int64
	Currency    string
	Status      string
}

// Provider is a payment provider a company has its own account with. The
// secret key of that account is passed to each call and kept nowhere.
type Provider interface {
	// Name is what the provider is stored and addressed by; Title what people
	// call it.
	Name() string
	Title() string
	// CheckKey and CheckWebhookSecret look at the shape of what was pasted.
	CheckKey(secretKey string) (KeyInfo, error)
	CheckWebhookSecret(secret string) error
	// Verify asks the provider whether the key works for checkouts.
	Verify(ctx context.Context, secretKey string) error
	// WebhookEvents are the events the company must have sent to its address.
	WebhookEvents() []string
	// Minor writes an amount the way the provider counts it, and refuses one it
	// cannot charge exactly. Major is its reverse.
	Minor(amount decimal.Decimal, currency string) (int64, error)
	Major(minor int64, currency string) decimal.Decimal
	CreateCheckout(ctx context.Context, secretKey string, req CheckoutRequest) (*Checkout, error)
	Checkout(ctx context.Context, secretKey, id string) (*Checkout, error)
	// ExpireCheckout ends an open page so that nobody can pay on it any more.
	ExpireCheckout(ctx context.Context, secretKey, id string) error
	// ParseWebhook checks the signature against the company's own secret and
	// reads the message.
	ParseWebhook(payload []byte, header http.Header, secret string, now time.Time) (*Event, error)
	Refund(ctx context.Context, secretKey string, req RefundRequest) (*Refund, error)
	// PaymentURL is where the company's staff see the payment at the provider.
	PaymentURL(paymentID string, live bool) string
}
