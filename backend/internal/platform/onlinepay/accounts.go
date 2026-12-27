package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// SealPurpose is the key the stored secrets are sealed under.
	SealPurpose = "online-payments"
	// WebhookPath is where providers call, below /api/v1/public, followed by
	// the provider's name and the company's webhook key.
	WebhookPath = "/payment-webhooks"
	// AccountByWebhookKeySQL finds the company a webhook address belongs to
	// before any tenant is known (publicpage.Open).
	AccountByWebhookKeySQL = `SELECT tenant_id::text, company_id, id FROM online_payment_accounts WHERE webhook_key = $1`

	webhookKeyBytes = 24
)

// Account is a company's connection to its payment provider, as its settings
// page shows it. It never carries a key.
type Account struct {
	Provider string `json:"provider"`
	// ProviderTitle is what people call the provider.
	ProviderTitle string `json:"provider_title"`
	// KeyHint is the end of the secret key, to tell keys apart.
	KeyHint string `json:"key_hint"`
	// Live is false for a key of the provider's test mode.
	Live bool `json:"live"`
	// WebhookURL is the address to give the provider, "" on a server that does
	// not know its own; WebhookEvents are the events to send there.
	WebhookURL       string     `json:"webhook_url"`
	WebhookEvents    []string   `json:"webhook_events"`
	WebhookSecretSet bool       `json:"webhook_secret_set"`
	WebhookSeenAt    *time.Time `json:"webhook_seen_at"`
	// PayInvoices lets customers pay invoices from the invoice's page.
	PayInvoices bool `json:"pay_invoices"`
	// PayOrders lets the guests of the online ordering page pay there.
	PayOrders bool       `json:"pay_orders"`
	CheckedAt *time.Time `json:"checked_at"`
}

// Change is what a company fills in. A key or signing secret left empty keeps
// the stored one.
type Change struct {
	Provider      string `json:"provider"`
	SecretKey     string `json:"secret_key"`
	WebhookSecret string `json:"webhook_secret"`
	PayInvoices   *bool  `json:"pay_invoices"`
	PayOrders     *bool  `json:"pay_orders"`
	// Live says which account a key belongs to that does not say so itself.
	Live *bool `json:"live"`
}

// Service keeps the accounts and the payments started through them.
type Service struct {
	cfg           config.Config
	pool          db.Pool
	tx            db.TxManager
	box           *secretbox.Box
	audit         audit.Writer
	now           func(context.Context) time.Time
	providers     map[string]Provider
	providerOrder []string

	mu                 sync.RWMutex
	settlers           map[string]Settler
	refundJobDone      func(context.Context, RefundJob, Refunded) error
	refundJobGivenBack func(context.Context, RefundJob) (bool, error)
}

// New returns the service. The first provider is the one a company gets when
// it names none.
func New(cfg config.Config, pool db.Pool, tx db.TxManager, writer audit.Writer, now func(context.Context) time.Time, providers ...Provider) *Service {
	s := &Service{
		cfg: cfg, pool: pool, tx: tx, audit: writer, now: now,
		box:       secretbox.NewWithRotation(cfg.EncryptionKey, cfg.EncryptionKeysPrevious, SealPurpose),
		providers: map[string]Provider{}, settlers: map[string]Settler{},
	}
	for _, p := range providers {
		if _, dup := s.providers[p.Name()]; !dup {
			s.providerOrder = append(s.providerOrder, p.Name())
		}
		s.providers[p.Name()] = p
	}
	return s
}

// Providers returns every configured payment provider in registration order.
func (s *Service) Providers() []ProviderInfo {
	if s == nil {
		return nil
	}
	out := make([]ProviderInfo, 0, len(s.providerOrder))
	for _, name := range s.providerOrder {
		p := s.providers[name]
		if p == nil {
			continue
		}
		events := p.WebhookEvents()
		out = append(out, ProviderInfo{
			Name:          p.Name(),
			Title:         p.Title(),
			WebhookEvents: append([]string(nil), events...),
		})
	}
	return out
}

func (s *Service) record(ctx context.Context, entityType, entityID, action string, payload map[string]any) {
	if s.audit != nil {
		s.audit.Write(ctx, entityType, entityID, action, payload)
	}
}

type stored struct {
	id, provider                string
	secretSealed, webhookSealed string
	webhookKey, keyHint         string
	live, payInvoices           bool
	payOrders                   bool
	checkedAt, webhookSeenAt    *time.Time
}

func (s *Service) load(ctx context.Context) (*stored, error) { return s.read(ctx, "") }

func (s *Service) read(ctx context.Context, lock string) (*stored, error) {
	if s == nil || s.pool == nil {
		return nil, nil //nolint:nilnil // No account is an answer.
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, nil //nolint:nilnil // No company, no account.
	}
	var a stored
	err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT id, provider, secret_key_sealed, webhook_secret_sealed, webhook_key, key_hint,
			live, pay_invoices, pay_orders, checked_at, webhook_seen_at
		FROM online_payment_accounts WHERE tenant_id = $1 AND company_id = $2 `+lock, scope.TenantID, scope.CompanyID).
		Scan(&a.id, &a.provider, &a.secretSealed, &a.webhookSealed, &a.webhookKey, &a.keyHint, &a.live, &a.payInvoices, &a.payOrders, &a.checkedAt, &a.webhookSeenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // No account is an answer.
	}
	if err != nil {
		return nil, fmt.Errorf("onlinepay: read the account: %w", err)
	}
	return &a, nil
}

func (s *Service) view(a *stored) *Account {
	if a == nil {
		return nil
	}
	out := &Account{
		Provider: a.provider, ProviderTitle: a.provider, KeyHint: a.keyHint, Live: a.live,
		WebhookSecretSet: a.webhookSealed != "", WebhookSeenAt: a.webhookSeenAt, PayInvoices: a.payInvoices, PayOrders: a.payOrders, CheckedAt: a.checkedAt,
		WebhookEvents: []string{},
	}
	if p := s.providers[a.provider]; p != nil {
		out.ProviderTitle, out.WebhookEvents = p.Title(), p.WebhookEvents()
	}
	if origin := s.cfg.WebOrigin(); origin != "" {
		out.WebhookURL = origin + "/api/v1/public" + WebhookPath + "/" + a.provider + "/" + a.webhookKey
	}
	return out
}

// Get returns the account of the company in ctx, nil when it has none.
func (s *Service) Get(ctx context.Context) (*Account, error) {
	a, err := s.load(ctx)
	return s.view(a), err
}

func (s *Service) seal(ctx context.Context, secret string) (string, error) {
	return s.box.Seal(secret, tenant.FromContext(ctx).CompanyID)
}

func (s *Service) open(ctx context.Context, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	return s.box.Open(sealed, tenant.FromContext(ctx).CompanyID)
}

func invalid(field, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": field})
}

var (
	errAccountChanged = apperr.Conflict("The payment account was changed by someone else meanwhile. Reload the page and try again.")
	errPayingNow      = apperr.Conflict("A customer is starting a payment right now. Try again in a minute.")
)

// is reports the same connection: the provider and the key of it.
func (a *stored) is(b *stored) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.provider == b.provider && a.secretSealed == b.secretSealed
}

// change runs write with the company's account locked, as it is now. It refuses
// when the account is not the one the caller read before any more. Asking the
// provider takes seconds, so that comes before it, and what others saved
// meanwhile is kept.
func (s *Service) change(ctx context.Context, before *stored, write func(ctx context.Context, now *stored) error) error {
	return db.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ db.Tx) error {
		now, err := s.read(ctx, `FOR UPDATE`)
		if err != nil {
			return err
		}
		if !now.is(before) {
			return errAccountChanged
		}
		return write(ctx, now)
	})
}

// replace is change for a write that ends the use of the key of before: no
// payment opened with it can be followed afterwards. Open ones are closed
// first, and again when a customer started one meanwhile. See [Service.begin].
func (s *Service) replace(ctx context.Context, before *stored, write func(ctx context.Context, now *stored) error) error {
	for range 3 {
		if err := s.closeOpen(ctx, before); err != nil {
			return err
		}
		err := s.change(ctx, before, func(ctx context.Context, now *stored) error {
			open, err := s.attempts(ctx, `status IN ('created', 'processing')`, 1)
			if err != nil {
				return err
			}
			if len(open) > 0 {
				return errPayingNow
			}
			return write(ctx, now)
		})
		if !errors.Is(err, errPayingNow) {
			return err
		}
	}
	return errPayingNow
}

// Save connects the company's account or changes it. A new key is tried
// against the provider before it is kept, and customers are let pay only once
// the provider's messages can be checked.
func (s *Service) Save(ctx context.Context, c Change) (*Account, error) {
	if s == nil || s.pool == nil {
		return nil, apperr.NotImplemented("online payments need a database")
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("choose a company first")
	}
	c.Provider, c.SecretKey, c.WebhookSecret = strings.ToLower(strings.TrimSpace(c.Provider)), strings.TrimSpace(c.SecretKey), strings.TrimSpace(c.WebhookSecret)
	before, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	name := c.Provider
	if before != nil {
		if name == "" {
			name = before.provider
		} else if name != before.provider && c.SecretKey == "" {
			return nil, invalid("secret_key", "paste the key of the new provider")
		}
	}
	if name == "" {
		name = StripeName
	}
	provider := s.providers[name]
	if provider == nil {
		return nil, invalid("provider", "this payment provider is not supported")
	}
	changed := []string{}
	var newKey, newSecret string
	var keepSecret bool
	var info KeyInfo
	if c.SecretKey != "" {
		if info, err = provider.CheckKey(c.SecretKey); err != nil {
			return nil, invalid("secret_key", err.Error())
		}
		key := c.SecretKey
		if info.ModeUnknown {
			keeper, ok := provider.(modeKeeper)
			if !ok || c.Live == nil {
				return nil, invalid("live", "choose whether this key is from your sandbox or your live account")
			}
			info.Live, key = *c.Live, keeper.KeyWithMode(c.SecretKey, *c.Live)
		}
		if err := s.tryKey(ctx, provider, key); err != nil {
			return nil, err
		}
		// Test mode and live mode have separate webhook endpoints.
		if before != nil && before.provider == name && before.live == info.Live {
			if keepSecret, err = s.sameAccount(ctx, provider, before, key); err != nil {
				return nil, err
			}
		}
		if newKey, err = s.seal(ctx, key); err != nil {
			return nil, fmt.Errorf("onlinepay: seal the key: %w", err)
		}
		changed = append(changed, "secret_key")
	} else if before == nil || before.secretSealed == "" {
		return nil, invalid("secret_key", "paste the secret key from "+provider.Title())
	}
	if c.WebhookSecret != "" {
		if err := provider.CheckWebhookSecret(c.WebhookSecret); err != nil {
			return nil, invalid("webhook_secret", err.Error())
		}
		if newSecret, err = s.seal(ctx, c.WebhookSecret); err != nil {
			return nil, fmt.Errorf("onlinepay: seal the signing secret: %w", err)
		}
		changed = append(changed, "webhook_secret")
	}
	change := s.change
	if newKey != "" && before != nil {
		change = s.replace
	}
	var row stored
	err = change(ctx, before, func(ctx context.Context, now *stored) error {
		row = stored{webhookKey: newWebhookKey()}
		if now != nil {
			row = *now
		}
		if newKey != "" {
			if !keepSecret {
				row.webhookSealed, row.webhookSeenAt = "", nil
			}
			checked := s.now(ctx)
			row.secretSealed, row.keyHint, row.live, row.checkedAt = newKey, c.SecretKey[len(c.SecretKey)-4:], info.Live, &checked
		}
		row.provider = name
		if newSecret != "" {
			row.webhookSealed = newSecret
		}
		if c.PayInvoices != nil {
			row.payInvoices = *c.PayInvoices
		}
		if c.PayOrders != nil {
			row.payOrders = *c.PayOrders
		}
		if row.webhookSealed == "" {
			if (c.PayInvoices != nil && *c.PayInvoices) || (c.PayOrders != nil && *c.PayOrders) {
				return invalid("webhook_secret", "paste the signing secret first: without it a payment cannot be confirmed")
			}
			row.payInvoices, row.payOrders = false, false
		}
		return s.keep(ctx, row, now == nil)
	})
	if err != nil {
		return nil, err
	}
	s.record(ctx, "Company", scope.CompanyID, "online_payments_changed", map[string]any{
		"provider": row.provider, "live": row.live, "pay_invoices": row.payInvoices, "pay_orders": row.payOrders, "changed": changed,
	})
	return s.Get(ctx)
}

// keep writes the account. A first one that somebody else was quicker to
// connect is not overwritten.
func (s *Service) keep(ctx context.Context, row stored, first bool) error {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.pool).Exec(ctx, `INSERT INTO online_payment_accounts
			(tenant_id, company_id, provider, secret_key_sealed, webhook_secret_sealed, webhook_key, key_hint, live, pay_invoices, checked_at,
				saved_by_id, pay_orders, webhook_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13)
		ON CONFLICT (tenant_id, company_id) DO UPDATE SET provider = EXCLUDED.provider, secret_key_sealed = EXCLUDED.secret_key_sealed,
			webhook_secret_sealed = EXCLUDED.webhook_secret_sealed, key_hint = EXCLUDED.key_hint, live = EXCLUDED.live,
			pay_invoices = EXCLUDED.pay_invoices, pay_orders = EXCLUDED.pay_orders, checked_at = EXCLUDED.checked_at,
			saved_by_id = EXCLUDED.saved_by_id, webhook_seen_at = EXCLUDED.webhook_seen_at, updated_at = now()
		WHERE NOT $14::boolean`,
		scope.TenantID, scope.CompanyID, row.provider, row.secretSealed, row.webhookSealed, row.webhookKey, row.keyHint, row.live,
		row.payInvoices, row.checkedAt, scope.UserID, row.payOrders, row.webhookSeenAt, first)
	if err != nil {
		return fmt.Errorf("onlinepay: keep the account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errAccountChanged
	}
	return nil
}

// sameAccount reports whether key is of the provider account that a is
// connected to: it is the same key, or it finds a payment that was opened with
// the key of a. Without such a payment nothing shows it, and the answer is no.
func (s *Service) sameAccount(ctx context.Context, provider Provider, a *stored, key string) (bool, error) {
	if old, err := s.open(ctx, a.secretSealed); err == nil && old == key {
		return true, nil
	}
	if a.webhookSealed == "" || a.checkedAt == nil {
		return false, nil
	}
	last, err := s.attempts(ctx, `provider = $3 AND created_at > $4 AND provider_session_id IS NOT NULL`, 1, a.provider, *a.checkedAt)
	if err != nil || len(last) == 0 {
		return false, err
	}
	_, err = provider.Checkout(ctx, key, last[0].SessionID)
	var refused *ProviderError
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ErrKeyPermission), errors.As(err, &refused) && refused.Status == http.StatusNotFound:
		return false, nil
	}
	logging.LogInfraWarning(ctx, "onlinepay.verify_failed", "onlinepay.Service.Save", "same_account", err)
	return false, apperr.ServiceUnavailable(provider.Title() + " could not be reached to check the key. Try again in a minute.")
}

func (s *Service) tryKey(ctx context.Context, provider Provider, key string) error {
	err := provider.Verify(ctx, key)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrKeyRefused):
		return invalid("secret_key", provider.Title()+" does not know this key. Copy it again from "+provider.Title()+".")
	case errors.Is(err, ErrKeyPermission):
		if provider.Name() == StripeName {
			return invalid("secret_key", "this key may not create payments. In "+provider.Title()+", give it write access to Checkout Sessions.")
		}
		return invalid("secret_key", "this key may not create payments. Check its permissions in "+provider.Title()+".")
	}
	logging.LogInfraWarning(ctx, "onlinepay.verify_failed", "onlinepay.Service.Save", "verify", err)
	return apperr.ServiceUnavailable(provider.Title() + " could not be reached to check the key. Try again in a minute.")
}

// Remove disconnects the company's account. Payments that are still open are
// closed at the provider first, so that nothing is paid afterwards that this
// server would not hear of.
func (s *Service) Remove(ctx context.Context) error {
	before, err := s.load(ctx)
	if err != nil || before == nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	if err := s.replace(ctx, before, func(ctx context.Context, _ *stored) error {
		if _, err := db.Querier(ctx, s.pool).Exec(ctx, `DELETE FROM online_payment_accounts WHERE tenant_id = $1 AND company_id = $2`,
			scope.TenantID, scope.CompanyID); err != nil {
			return fmt.Errorf("onlinepay: remove the account: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	s.record(ctx, "Company", scope.CompanyID, "online_payments_removed", map[string]any{"provider": before.provider})
	return nil
}

// closeOpen ends every payment of the account that can still be paid and
// records the ones that were paid meanwhile. It loops in batches of 500 so a
// busy account cannot leave open attempts behind, and refuses while any
// payment cannot be ended.
func (s *Service) closeOpen(ctx context.Context, a *stored) error {
	provider := s.providers[a.provider]
	var key string
	seen := map[string]struct{}{}
	for {
		open, err := s.attempts(ctx, `status IN ('created', 'processing')`, 500)
		if err != nil || len(open) == 0 {
			return err
		}
		if key == "" {
			key, err = s.open(ctx, a.secretSealed)
			if err != nil || provider == nil || key == "" {
				return apperr.Conflict("Some payments are still open and the stored key cannot be read to close them. Wait an hour for them to end, then try again.")
			}
		}
		for i := range open {
			if _, dup := seen[open[i].ID]; dup {
				return apperr.Conflict("A customer's payment could not be closed. Try again in a minute.")
			}
			seen[open[i].ID] = struct{}{}
			switch err := s.retire(ctx, provider, key, &open[i]); {
			case err == nil || errors.Is(err, errJustPaid):
			case errors.Is(err, errProcessing):
				return apperr.Conflict("A customer's payment is still being processed. Try again when it has finished.")
			case errors.Is(err, errUnavailable):
				return apperr.Conflict(provider.Title() + " could not be reached to close the payments that are still open. Try again in a minute.")
			default:
				return err
			}
		}
	}
}

// ready returns the account of a company that takes payments for purpose with
// its provider and key, or errUnavailable.
func (s *Service) ready(ctx context.Context, purpose string) (*stored, Provider, string, error) {
	a, err := s.load(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	if a == nil || !a.takes(purpose) {
		return nil, nil, "", errUnavailable
	}
	provider, key, err := s.keys(ctx, a)
	return a, provider, key, err
}

func (a *stored) takes(purpose string) bool {
	if a.secretSealed == "" || a.webhookSealed == "" {
		return false
	}
	switch purpose {
	case PurposeInvoice:
		return a.payInvoices
	case PurposeOrder:
		return a.payOrders
	}
	return false
}

func (s *Service) keys(ctx context.Context, a *stored) (Provider, string, error) {
	provider := s.providers[a.provider]
	key, err := s.open(ctx, a.secretSealed)
	if err != nil {
		logging.LogInfraFailure(ctx, "onlinepay.key_unreadable", "onlinepay.Service.keys", "open", err)
	}
	if err != nil || provider == nil || key == "" {
		return nil, "", errUnavailable
	}
	return provider, key, nil
}

func (s *Service) heard(ctx context.Context) {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE online_payment_accounts SET webhook_seen_at = $3
		WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID, s.now(ctx)); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "onlinepay.webhook_seen_failed", logging.ErrorAttr(err))
	}
}
