package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// checkoutLife is how long a page to pay on stays open. The amount is what
	// was due when it was opened, so it is not left open for a day.
	checkoutLife = time.Hour
	// reuseMargin is the least time a page must have left to be handed out again.
	reuseMargin = 10 * time.Minute
	leastLife   = 35 * time.Minute
)

var (
	errUnavailable = apperr.Conflict("Online payment is not available for this document right now.")
	errTryAgain    = apperr.Conflict("Your payment is being prepared. Try again in a moment.")
	errProcessing  = apperr.Conflict("A payment for this document is already being processed.")
	errJustPaid    = apperr.Conflict("This document was just paid. Reload the page.")
	errNoWebhook   = apperr.NotFoundMsg("not found")
)

// Settler says what a payment that arrived means for the record it was paid
// for. Each purpose has one.
type Settler interface {
	// Settle records the money for the record. A refusal (a client error: the
	// record was closed meanwhile, its period is locked) is followed by Hold.
	// It runs in the transaction that marks the attempt.
	Settle(ctx context.Context, a Attempt) (Outcome, error)
	// Hold records money Settle refused in the safest place there is; why is
	// Settle's refusal. A refusal here leaves the money unrecorded for a person
	// to deal with.
	Hold(ctx context.Context, a Attempt, why error) (Outcome, error)
	// Tell tells the people who can deal with an attempt that needs review. It
	// runs after the attempt was saved, and what it returns is only logged.
	Tell(ctx context.Context, a Attempt) error
}

// Outcome is what a Settler did with the money.
type Outcome struct {
	// PaymentID is the payment it recorded, "" when it recorded none.
	PaymentID string
	// Applied is true when the money went to the record it was paid for.
	Applied bool
	// Review is why a person must look, "" when nobody has to; Note says it in
	// words for the company's staff.
	Review string
	Note   string
}

// Handle makes settler answer for the payments of purpose.
func (s *Service) Handle(purpose string, settler Settler) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.settlers[purpose] = settler
	s.mu.Unlock()
}

func (s *Service) settler(purpose string) Settler {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settlers[purpose]
}

// Standing is where paying a record online stands.
type Standing struct {
	// Ready is true when a payment of the amount can be started now.
	Ready bool
	// Open is the attempt that may still take money, Last the newest one that
	// cannot.
	Open *Attempt
	Last *Attempt
}

// Offer reports whether the record can be paid online for amount, and what
// was tried so far.
func (s *Service) Offer(ctx context.Context, purpose, referenceID string, amount decimal.Decimal, currency string) (Standing, error) {
	var out Standing
	if s == nil || s.pool == nil {
		return out, nil
	}
	account, err := s.load(ctx)
	if err != nil {
		return out, err
	}
	if out.Open, err = s.openFor(ctx, purpose, referenceID); err != nil {
		return out, err
	}
	if out.Last, err = s.one(ctx, `purpose = $3 AND reference_id = $4 AND status NOT IN ('created', 'processing')
		ORDER BY created_at DESC, id LIMIT 1`, purpose, referenceID); err != nil {
		return out, err
	}
	if account == nil || !account.takes(purpose) || !amount.IsPositive() {
		return out, nil
	}
	if provider := s.providers[account.provider]; provider != nil {
		_, err := provider.Minor(amount, currency)
		out.Ready = err == nil
	}
	return out, nil
}

// Order asks for a page to pay a record on.
type Order struct {
	Purpose     string
	ReferenceID string
	// Amount is what is due now, as the server computed it.
	Amount   decimal.Decimal
	Currency string
	// Description is what the payer reads beside the amount.
	Description string
	// ReturnURL is the page the payer comes back to, paid or not. It must not
	// carry a secret: the provider keeps it.
	ReturnURL string
}

// Started is the provider's page for an order.
type Started struct {
	URL string `json:"url"`
}

// Start returns the page to pay o on: the one already open for the same
// amount, or a new one. A record has one open page at a time, so two clicks
// do not make two payments.
func (s *Service) Start(ctx context.Context, o Order) (*Started, error) {
	if s == nil || s.pool == nil {
		return nil, errUnavailable
	}
	provider, key, err := s.ready(ctx, o.Purpose)
	if err != nil {
		return nil, err
	}
	currency := strings.ToUpper(strings.TrimSpace(o.Currency))
	minor, err := provider.Minor(o.Amount, currency)
	if err != nil || o.ReferenceID == "" || !returnable(o.ReturnURL) {
		return nil, errUnavailable
	}
	for range 2 {
		open, err := s.openFor(ctx, o.Purpose, o.ReferenceID)
		if err != nil {
			return nil, err
		}
		if open == nil {
			expires := s.now(ctx).Add(checkoutLife).UTC().Truncate(time.Second)
			if open, err = s.insert(ctx, Attempt{
				Provider: provider.Name(), Purpose: o.Purpose, ReferenceID: o.ReferenceID, Amount: o.Amount, AmountMinor: minor,
				Currency: currency, ReturnURL: o.ReturnURL, ExpiresAt: &expires,
			}); err != nil {
				return nil, err
			}
			if open == nil {
				continue
			}
		}
		// A page that is not open yet is asked for with the life it was given,
		// and the provider wants half an hour of it.
		least := reuseMargin
		if open.SessionID == "" {
			least = leastLife
		}
		fits := open.Provider == provider.Name() && open.AmountMinor == minor && open.Currency == currency && open.ReturnURL == o.ReturnURL &&
			open.ExpiresAt != nil && open.ExpiresAt.After(s.now(ctx).Add(least))
		switch {
		case open.Status == StatusProcessing:
			return nil, errProcessing
		case fits && open.SessionID != "" && open.CheckoutURL != "":
			return &Started{URL: open.CheckoutURL}, nil
		case fits:
			return s.openCheckout(ctx, provider, key, open, o.Description)
		}
		if err := s.retire(ctx, provider, key, open); err != nil {
			return nil, err
		}
	}
	return nil, errTryAgain
}

// returnable reports an https address (http on this machine) without a
// fragment or a query to carry something away in.
func returnable(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Fragment != "" || u.RawQuery != "" || u.User != nil {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))
}

func (s *Service) openCheckout(ctx context.Context, provider Provider, key string, a *Attempt, description string) (*Started, error) {
	checkout, err := provider.CreateCheckout(ctx, key, CheckoutRequest{
		Key: a.ID, AmountMinor: a.AmountMinor, Currency: a.Currency, Description: description,
		SuccessURL: a.ReturnURL + "?pay=done", CancelURL: a.ReturnURL + "?pay=back", ExpiresAt: *a.ExpiresAt,
	})
	if errors.Is(err, ErrBusy) {
		return nil, errTryAgain
	}
	if err != nil {
		logging.LogInfraWarning(ctx, "onlinepay.checkout_failed", "onlinepay.Service.Start", "create_checkout", err)
		if _, err := s.set(ctx, a.ID, `status = 'failed'`, `status = 'created' AND provider_session_id IS NULL`); err != nil {
			return nil, err
		}
		return nil, errUnavailable
	}
	// The page is kept under its attempt whatever became of the attempt
	// meanwhile: money paid on it must find its way back.
	kept, err := s.set(ctx, a.ID, `provider_session_id = $4, checkout_url = $5`, `(provider_session_id IS NULL OR provider_session_id = $4)`, checkout.ID, checkout.URL)
	if err != nil {
		return nil, err
	}
	if kept == nil || kept.Status != StatusCreated || kept.SessionID != checkout.ID {
		if err := provider.ExpireCheckout(ctx, key, checkout.ID); err != nil {
			logging.LogInfraWarning(ctx, "onlinepay.expire_failed", "onlinepay.Service.Start", "expire_checkout", err)
		}
		return nil, errTryAgain
	}
	return &Started{URL: checkout.URL}, nil
}

// retire ends an open attempt so that another can be started, and records it
// when it turns out to have been paid.
func (s *Service) retire(ctx context.Context, provider Provider, key string, a *Attempt) error {
	if a.Provider != provider.Name() {
		return errUnavailable
	}
	if a.SessionID == "" {
		_, err := s.set(ctx, a.ID, `status = 'expired'`, `status = 'created' AND provider_session_id IS NULL`)
		return err
	}
	if a.Status == StatusCreated {
		if err := provider.ExpireCheckout(ctx, key, a.SessionID); err == nil {
			_, err := s.set(ctx, a.ID, `status = 'expired'`, `status = 'created'`)
			return err
		}
	}
	// It could not be ended: it was paid, or has ended by itself.
	checkout, err := provider.Checkout(ctx, key, a.SessionID)
	if err != nil {
		logging.LogInfraWarning(ctx, "onlinepay.lookup_failed", "onlinepay.Service.retire", "checkout", err)
		return errUnavailable
	}
	if err := s.applyCheckout(ctx, a.Provider, checkout, nil); err != nil {
		return err
	}
	switch checkout.State {
	case CheckoutExpired, CheckoutFailed:
		return nil
	case CheckoutProcessing:
		return errProcessing
	case CheckoutPaid:
		return errJustPaid
	}
	return errUnavailable
}

// Confirm asks the provider where the record's open payment stands and
// records the answer, so that a payer who comes back from the provider's page
// does not wait for its webhook.
func (s *Service) Confirm(ctx context.Context, purpose, referenceID string) error {
	if s == nil || s.pool == nil {
		return nil
	}
	open, err := s.openFor(ctx, purpose, referenceID)
	if err != nil || open == nil || open.SessionID == "" {
		return err
	}
	account, err := s.load(ctx)
	if err != nil || account == nil || account.provider != open.Provider {
		return err
	}
	provider, key, err := s.keys(ctx, account)
	if err != nil {
		return err
	}
	checkout, err := provider.Checkout(ctx, key, open.SessionID)
	if err != nil {
		return fmt.Errorf("onlinepay: ask the provider about a payment: %w", err)
	}
	return s.applyCheckout(ctx, open.Provider, checkout, nil)
}

// Webhook takes a message the provider sent to the address of the company in
// ctx. It answers nil only once what the message says is stored.
func (s *Service) Webhook(ctx context.Context, providerName string, payload []byte, header http.Header) error {
	account, err := s.load(ctx)
	if err != nil {
		return err
	}
	if account == nil || account.provider != providerName || s.providers[providerName] == nil {
		return errNoWebhook
	}
	secret, err := s.open(ctx, account.webhookSealed)
	if err != nil {
		logging.LogInfraFailure(ctx, "onlinepay.webhook_secret_unreadable", "onlinepay.Service.Webhook", "open", err)
	}
	if err != nil || secret == "" {
		return apperr.ServiceUnavailable("the signing secret of this address is not set")
	}
	event, err := s.providers[providerName].ParseWebhook(payload, header, secret, s.now(ctx))
	if err != nil {
		if !errors.Is(err, ErrSignature) {
			logging.LogInfraWarning(ctx, "onlinepay.webhook_unreadable", "onlinepay.Service.Webhook", "parse", err)
			return apperr.BadRequest("the message cannot be read")
		}
		return apperr.BadRequest("invalid signature")
	}
	s.heard(ctx)
	switch event.Kind {
	case EventCheckout:
		return s.applyCheckout(ctx, providerName, event.Checkout, event)
	case EventRefund:
		return s.applyRefund(ctx, providerName, event)
	}
	return nil
}

// claim notes that event is being handled. It reports false for one that was
// handled before.
func (s *Service) claim(ctx context.Context, provider string, event *Event) (bool, error) {
	if event == nil {
		return true, nil
	}
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.pool).Exec(ctx, `INSERT INTO online_payment_events (tenant_id, company_id, provider, event_id, event_type)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id, company_id, provider, event_id) DO NOTHING`,
		scope.TenantID, scope.CompanyID, provider, event.ID, event.Type)
	if err != nil {
		return false, fmt.Errorf("onlinepay: note a provider event: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// find is the attempt a checkout belongs to: the one that holds its id, or
// the one it names when this server lost the answer that carried the id.
func (s *Service) find(ctx context.Context, provider string, checkout *Checkout) (*Attempt, error) {
	a, err := s.one(ctx, `provider = $3 AND provider_session_id = $4`, provider, checkout.ID)
	if err != nil || a != nil || checkout.Reference == "" {
		return a, err
	}
	return s.one(ctx, `provider = $3 AND id = $4 AND provider_session_id IS NULL`, provider, checkout.Reference)
}

// errInsideTx guards the promise that each try to record a payment commits or
// leaves nothing: joined to a caller's transaction, a refused try would leave
// its writes behind.
var errInsideTx = errors.New("onlinepay: a payment is recorded outside any other transaction")

func (s *Service) applyCheckout(ctx context.Context, provider string, checkout *Checkout, event *Event) error {
	if db.TxFromContext(ctx) != nil {
		return errInsideTx
	}
	found, err := s.find(ctx, provider, checkout)
	if err != nil {
		return err
	}
	if found == nil {
		// A checkout the company made elsewhere with the same account.
		return nil
	}
	if checkout.State == CheckoutPaid {
		return s.settle(ctx, found.ID, checkout, event)
	}
	return s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if fresh, err := s.claim(ctx, provider, event); err != nil || !fresh {
			return err
		}
		a, err := s.byID(ctx, found.ID, true)
		if err != nil || a == nil || a.settled() {
			return err
		}
		status := a.Status
		switch {
		case checkout.State == CheckoutProcessing && a.Status == StatusCreated:
			status = StatusProcessing
		case checkout.State == CheckoutExpired && a.Status == StatusCreated:
			status = StatusExpired
		case checkout.State == CheckoutFailed && a.Open():
			status = StatusFailed
		}
		_, err = s.set(ctx, a.ID, `status = $4, provider_session_id = COALESCE(provider_session_id, $5),
			provider_payment_id = COALESCE(NULLIF($6, ''), provider_payment_id)`, `true`, status, checkout.ID, checkout.PaymentID)
		return err
	})
}

// settle records a paid checkout once. The Settler is tried first; what it
// refuses is held; what cannot be held either is kept as money that is not in
// the books. Each try is one transaction with the attempt locked, so two
// messages about the same payment record it once, and a try that fails for a
// reason of this server's leaves nothing behind and is made again when the
// provider sends the message again.
func (s *Service) settle(ctx context.Context, attemptID string, checkout *Checkout, event *Event) error {
	first, err := s.byID(ctx, attemptID, false)
	if err != nil || first == nil {
		return err
	}
	settler := s.settler(first.Purpose)
	steps := []func(context.Context, Attempt, error) (Outcome, error){
		func(_ context.Context, a Attempt, why error) (Outcome, error) {
			return Outcome{Review: ReviewNotRecorded, Note: s.unrecorded(a, why)}, nil
		},
	}
	if settler != nil {
		steps = append([]func(context.Context, Attempt, error) (Outcome, error){
			func(ctx context.Context, a Attempt, _ error) (Outcome, error) { return settler.Settle(ctx, a) },
			settler.Hold,
		}, steps...)
	}
	var why error
	for _, step := range steps {
		saved, err := s.settleStep(ctx, first, checkout, event, step, why)
		// A refusal may be two writers meeting on the same record: once more
		// before the money goes the less exact way.
		if err != nil && apperr.IsClientStatus(err) {
			saved, err = s.settleStep(ctx, first, checkout, event, step, why)
		}
		if err == nil {
			s.tell(ctx, settler, saved)
			return nil
		}
		if !apperr.IsClientStatus(err) {
			return err
		}
		why = err
	}
	return why
}

func (s *Service) settleStep(
	ctx context.Context, first *Attempt, checkout *Checkout, event *Event,
	step func(context.Context, Attempt, error) (Outcome, error), why error,
) (*Attempt, error) {
	attemptID := first.ID
	var saved *Attempt
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		saved = nil
		if fresh, err := s.claim(ctx, first.Provider, event); err != nil || !fresh {
			return err
		}
		a, err := s.byID(ctx, attemptID, true)
		if err != nil || a == nil || a.settled() {
			return err
		}
		a.SessionID, a.ProviderPaymentID = checkout.ID, checkout.PaymentID
		paidAt := s.now(ctx)
		a.PaidAt = &paidAt
		var out Outcome
		if checkout.AmountMinor != a.AmountMinor || !strings.EqualFold(checkout.Currency, a.Currency) {
			out = Outcome{Review: ReviewAmountMismatch, Note: s.mismatch(*a, checkout)}
		} else if out, err = step(ctx, *a, why); err != nil {
			return err
		}
		status := StatusNeedsReview
		if out.Applied {
			status = StatusPaid
		}
		saved, err = s.set(ctx, a.ID, `status = $4, provider_session_id = $5, provider_payment_id = $6, paid_at = $7,
				payment_id = NULLIF($8, ''), review_reason = $9, review_note = $10, reviewed_at = NULL, reviewed_by_id = NULL`, `true`,
			status, checkout.ID, checkout.PaymentID, paidAt, out.PaymentID, out.Review, out.Note)
		return err
	})
	return saved, err
}

func (s *Service) tell(ctx context.Context, settler Settler, a *Attempt) {
	if a == nil || !a.NeedsReview() {
		return
	}
	logging.InfraEvent(ctx, slog.LevelWarn, "onlinepay.needs_review",
		slog.String("attempt_id", a.ID), slog.String("purpose", a.Purpose), slog.String("reason", a.ReviewReason))
	if settler == nil {
		return
	}
	if err := settler.Tell(ctx, *a); err != nil {
		logging.LogInfraWarning(ctx, "onlinepay.tell_failed", "onlinepay.Service.tell", "notify", err)
	}
}

func (s *Service) money(minor int64, currency, provider string) string {
	if p := s.providers[provider]; p != nil {
		return currency + " " + p.Major(minor, currency).String()
	}
	return currency
}

func (s *Service) title(provider string) string {
	if p := s.providers[provider]; p != nil {
		return p.Title()
	}
	return "The payment provider"
}

func (s *Service) unrecorded(a Attempt, why error) string {
	note := s.title(a.Provider) + " took " + s.money(a.AmountMinor, a.Currency, a.Provider) + " and it is not in your books."
	if why != nil {
		note += " Reason: " + apperr.ClientMessage(why) + "."
	}
	return note + " Record this payment by hand, or refund it in " + s.title(a.Provider) + "."
}

func (s *Service) mismatch(a Attempt, checkout *Checkout) string {
	return s.title(a.Provider) + " took " + s.money(checkout.AmountMinor, strings.ToUpper(checkout.Currency), a.Provider) +
		" where " + s.money(a.AmountMinor, a.Currency, a.Provider) + " was asked for. Nothing was recorded: check the payment in " +
		s.title(a.Provider) + " and record it by hand."
}

// applyRefund notes money given back at the provider. The books are not
// changed: whether the invoice is open again, credited or written off is for
// a person to say. A refund made with Refund is not news.
func (s *Service) applyRefund(ctx context.Context, provider string, event *Event) error {
	if db.TxFromContext(ctx) != nil {
		return errInsideTx
	}
	var saved *Attempt
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		saved = nil
		if fresh, err := s.claim(ctx, provider, event); err != nil || !fresh {
			return err
		}
		a, err := s.one(ctx, `provider = $3 AND provider_payment_id = $4 FOR UPDATE`, provider, event.PaymentID)
		if err != nil || a == nil || event.RefundedMinor <= a.RefundedMinor {
			return err
		}
		status := a.Status
		if a.Status == StatusPaid && event.RefundedMinor >= a.AmountMinor {
			status = StatusRefunded
		}
		// What this server asked for itself is in the books by who asked.
		asked, _, err := s.askedBack(ctx, a.ID, "")
		if err != nil {
			return err
		}
		if event.RefundedMinor <= asked {
			_, err = s.set(ctx, a.ID, `status = $4, refunded_minor = $5`, `true`, status, event.RefundedMinor)
			return err
		}
		reason, note := ReviewRefunded, s.title(provider)+" gave back "+s.money(event.RefundedMinor, a.Currency, provider)+
			" of this payment. Your books were not changed: record the refund there."
		if a.NeedsReview() && a.ReviewReason != ReviewRefunded {
			reason, note = a.ReviewReason, a.ReviewNote+" "+note
		}
		saved, err = s.set(ctx, a.ID, `status = $4, refunded_minor = $5, review_reason = $6, review_note = $7,
			reviewed_at = NULL, reviewed_by_id = NULL`, `true`, status, event.RefundedMinor, reason, note)
		return err
	})
	if err != nil {
		return err
	}
	if saved != nil {
		s.tell(ctx, s.settler(saved.Purpose), saved)
	}
	return nil
}
