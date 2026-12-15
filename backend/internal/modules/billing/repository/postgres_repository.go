package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Repository handles persistence for Stripe billing data.
type Repository struct {
	postgres.RepoBase
}

// NewRepository creates a new billing repository.
func NewRepository(pool db.Pool) *Repository {
	return &Repository{RepoBase: postgres.RepoBase{Pool: pool}}
}

var _ types.Repository = (*Repository)(nil)

// jsonOrEmpty returns raw, or an empty JSON object when raw is empty.
func jsonOrEmpty(raw json.RawMessage) []byte {
	if len(raw) == 0 {
		return []byte(`{}`)
	}
	return raw
}

// ---------------------------------------------------------------------------
// Customers
// ---------------------------------------------------------------------------

// GetCustomerByTenant returns the Stripe customer linked to a tenant, or nil.
func (r *Repository) GetCustomerByTenant(ctx context.Context, tenantID string) (*types.StripeCustomer, error) {
	ctx = r.ReadCtx(ctx)
	var c types.StripeCustomer
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT id, tenant_id::text, stripe_customer_id, COALESCE(stripe_email, ''), COALESCE(name, ''),
		       currency, balance, delinquent, COALESCE(default_payment_method_id, ''), metadata, created_at, updated_at
		  FROM stripe_customers
		 WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantID,
	).Scan(
		&c.ID, &c.TenantID, &c.StripeCustomerID, &c.StripeEmail, &c.Name,
		&c.Currency, &c.Balance, &c.Delinquent, &c.DefaultPaymentMethodID, &c.Metadata, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.get_customer_failed", "billing.repository.GetCustomerByTenant", "query", err)
	}
	return &c, nil
}

// TenantIDForStripeCustomer returns the tenant owning stripeCustomerID, or ""
// when no live row claims it.
func (r *Repository) TenantIDForStripeCustomer(ctx context.Context, stripeCustomerID string) (string, error) {
	stripeCustomerID = strings.TrimSpace(stripeCustomerID)
	if stripeCustomerID == "" {
		return "", nil
	}
	// Read the primary: a replica may not have the row checkout just wrote.
	rows, err := r.Querier(ctx).Query(ctx,
		`SELECT DISTINCT tenant_id::text FROM stripe_customers
		  WHERE stripe_customer_id = $1 AND deleted_at IS NULL
		  LIMIT 2`, stripeCustomerID)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "billing.repo.tenant_for_customer_failed", "billing.repository.TenantIDForStripeCustomer", "query", err)
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "billing.repo.tenant_for_customer_failed", "billing.repository.TenantIDForStripeCustomer", "scan", err)
	}
	if len(tenants) != 1 {
		return "", nil
	}
	return tenants[0], nil
}

// UpsertCustomer writes a tenant's Stripe customer. A tenant has one customer:
// a second Stripe customer for the same tenant is ignored. A row written from
// a webhook event is only overwritten by an event at least as new; a row
// written without an event time (checkout) never overwrites one.
func (r *Repository) UpsertCustomer(ctx context.Context, c *types.StripeCustomer) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	currency := c.Currency
	if currency == "" {
		currency = "usd"
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO stripe_customers (
		  id, tenant_id, stripe_customer_id, stripe_email, name, currency, balance, delinquent,
		  default_payment_method_id, metadata, stripe_event_created_at
		)
		SELECT $1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6, $7, $8, NULLIF($9, ''), $10::jsonb, $11
		 WHERE NOT EXISTS (
		   SELECT 1 FROM stripe_customers
		    WHERE tenant_id = $2 AND stripe_customer_id <> $3 AND deleted_at IS NULL)
		ON CONFLICT (tenant_id, stripe_customer_id) WHERE deleted_at IS NULL DO UPDATE SET
		  stripe_email = EXCLUDED.stripe_email,
		  name = EXCLUDED.name,
		  currency = EXCLUDED.currency,
		  balance = EXCLUDED.balance,
		  delinquent = EXCLUDED.delinquent,
		  default_payment_method_id = EXCLUDED.default_payment_method_id,
		  metadata = EXCLUDED.metadata,
		  stripe_event_created_at = EXCLUDED.stripe_event_created_at,
		  updated_at = NOW()
		WHERE EXCLUDED.stripe_event_created_at IS NOT NULL
		  AND (stripe_customers.stripe_event_created_at IS NULL
		       OR EXCLUDED.stripe_event_created_at >= stripe_customers.stripe_event_created_at)`,
		c.ID, c.TenantID, c.StripeCustomerID, c.StripeEmail, c.Name, currency, c.Balance, c.Delinquent,
		c.DefaultPaymentMethodID, jsonOrEmpty(c.Metadata), c.EventCreatedAt,
	)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.upsert_customer_failed", "billing.repository.UpsertCustomer", "exec", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Subscriptions
// ---------------------------------------------------------------------------

const subscriptionColumns = `id, tenant_id::text, stripe_customer_id, stripe_subscription_id, stripe_price_id,
	COALESCE(plan_code, ''), status, quantity, cancel_at_period_end,
	current_period_start, current_period_end, canceled_at, ended_at,
	trial_start, trial_end, metadata, items, created_at, updated_at`

func scanSubscription(row pgx.Row) (*types.StripeSubscription, error) {
	var s types.StripeSubscription
	var items []byte
	err := row.Scan(
		&s.ID, &s.TenantID, &s.StripeCustomerID, &s.StripeSubscriptionID, &s.StripePriceID,
		&s.PlanCode, &s.Status, &s.Quantity, &s.CancelAtPeriodEnd,
		&s.CurrentPeriodStart, &s.CurrentPeriodEnd, &s.CanceledAt, &s.EndedAt,
		&s.TrialStart, &s.TrialEnd, &s.Metadata, &items, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(items, &s.Items); err != nil {
		return nil, fmt.Errorf("decode subscription items: %w", err)
	}
	return &s, nil
}

// GetActiveSubscription returns the tenant's newest subscription that Stripe
// still holds open, or nil. An unpaid or paused subscription is one: paying
// its invoice or resuming it in the portal brings it back, so a second
// checkout beside it would bill the workspace twice.
func (r *Repository) GetActiveSubscription(ctx context.Context, tenantID string) (*types.StripeSubscription, error) {
	ctx = r.ReadCtx(ctx)
	s, err := scanSubscription(r.Querier(ctx).QueryRow(ctx, `
		SELECT `+subscriptionColumns+`
		  FROM stripe_subscriptions
		 WHERE tenant_id = $1 AND status IN ('active','trialing','past_due','unpaid','paused','incomplete') AND deleted_at IS NULL
		 ORDER BY (status = 'incomplete'), created_at DESC, id LIMIT 1`, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.get_subscription_failed", "billing.repository.GetActiveSubscription", "query", err)
	}
	return s, nil
}

// UpsertSubscription inserts or updates a Stripe subscription record. Stripe
// does not guarantee delivery order, so a row is only overwritten by an event
// at least as new as the one that last wrote it (a same-second event cannot
// revive a canceled subscription).
func (r *Repository) UpsertSubscription(ctx context.Context, s *types.StripeSubscription) error {
	if s.ID == "" {
		s.ID = uuid.NewString()
	}
	items := s.Items
	if items == nil {
		items = []types.StripeSubscriptionItem{}
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("marshal subscription items: %w", err)
	}
	quantity := s.Quantity
	if quantity <= 0 {
		quantity = 1
	}
	_, err = r.Querier(ctx).Exec(ctx, `
		INSERT INTO stripe_subscriptions (
		  id, tenant_id, stripe_customer_id, stripe_subscription_id, stripe_price_id,
		  plan_code, status, quantity, cancel_at_period_end,
		  current_period_start, current_period_end, canceled_at, ended_at,
		  trial_start, trial_end, metadata, items, stripe_event_created_at
		)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::jsonb, $17::jsonb, $18)
		ON CONFLICT (tenant_id, stripe_subscription_id) WHERE deleted_at IS NULL DO UPDATE SET
		  status = EXCLUDED.status,
		  stripe_price_id = EXCLUDED.stripe_price_id,
		  plan_code = EXCLUDED.plan_code,
		  quantity = EXCLUDED.quantity,
		  cancel_at_period_end = EXCLUDED.cancel_at_period_end,
		  current_period_start = EXCLUDED.current_period_start,
		  current_period_end = EXCLUDED.current_period_end,
		  canceled_at = EXCLUDED.canceled_at,
		  ended_at = EXCLUDED.ended_at,
		  trial_start = EXCLUDED.trial_start,
		  trial_end = EXCLUDED.trial_end,
		  metadata = EXCLUDED.metadata,
		  items = EXCLUDED.items,
		  stripe_event_created_at = EXCLUDED.stripe_event_created_at,
		  updated_at = NOW()
		WHERE EXCLUDED.stripe_event_created_at IS NOT NULL
		  AND (
		    stripe_subscriptions.stripe_event_created_at IS NULL
		    OR EXCLUDED.stripe_event_created_at > stripe_subscriptions.stripe_event_created_at
		    OR (EXCLUDED.stripe_event_created_at = stripe_subscriptions.stripe_event_created_at
		        AND `+subscriptionStatusRankSQL("EXCLUDED.status")+` >= `+subscriptionStatusRankSQL("stripe_subscriptions.status")+`)
		  )`,
		s.ID, s.TenantID, s.StripeCustomerID, s.StripeSubscriptionID, s.StripePriceID,
		s.PlanCode, s.Status, quantity, s.CancelAtPeriodEnd,
		s.CurrentPeriodStart, s.CurrentPeriodEnd, s.CanceledAt, s.EndedAt,
		s.TrialStart, s.TrialEnd, jsonOrEmpty(s.Metadata), itemsJSON, s.EventCreatedAt,
	)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.upsert_subscription_failed", "billing.repository.UpsertSubscription", "exec", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Invoices
// ---------------------------------------------------------------------------

// ListInvoices returns invoices for a tenant, newest first.
func (r *Repository) ListInvoices(ctx context.Context, tenantID string, limit, offset int) ([]types.StripeInvoice, error) {
	ctx = r.ReadCtx(ctx)
	invoices, _, err := postgres.ScanListJSON[types.StripeInvoice](ctx, r.Querier(ctx), postgres.ListJSONOpts{
		Table:    "stripe_invoices",
		WhereSQL: "tenant_id = $1 AND deleted_at IS NULL",
		Args:     []any{tenantID},
		OrderBy:  "created_at DESC",
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.list_invoices_failed", "billing.repository.ListInvoices", "query", err)
	}
	return invoices, nil
}

// CountInvoices returns the total number of invoices for a tenant.
func (r *Repository) CountInvoices(ctx context.Context, tenantID string) (int, error) {
	ctx = r.ReadCtx(ctx)
	var total int
	err := r.Querier(ctx).QueryRow(ctx,
		`SELECT COUNT(*) FROM stripe_invoices WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantID,
	).Scan(&total)
	if err != nil {
		return 0, logging.LogInfraErrorAndReturn(ctx, "billing.repo.count_invoices_failed", "billing.repository.CountInvoices", "query", err)
	}
	return total, nil
}

// UpsertInvoice inserts or updates a Stripe invoice record, skipping events
// older than the one that last wrote the row (a late invoice.* must not flip a
// paid invoice back to open).
func (r *Repository) UpsertInvoice(ctx context.Context, inv *types.StripeInvoice) error {
	if inv.ID == "" {
		inv.ID = uuid.NewString()
	}
	currency := inv.Currency
	if currency == "" {
		currency = "usd"
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO stripe_invoices (
		  id, tenant_id, stripe_customer_id, stripe_invoice_id, stripe_subscription_id,
		  status, currency, amount_due, amount_paid, amount_remaining, subtotal, tax, total,
		  hosted_invoice_url, invoice_pdf, period_start, period_end, due_date, paid_at,
		  attempt_count, next_payment_attempt, metadata, stripe_event_created_at
		)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10, $11, $12, $13,
		        NULLIF($14, ''), NULLIF($15, ''), $16, $17, $18, $19, $20, $21, $22::jsonb, $23)
		ON CONFLICT (tenant_id, stripe_invoice_id) WHERE deleted_at IS NULL DO UPDATE SET
		  status = EXCLUDED.status,
		  currency = EXCLUDED.currency,
		  amount_due = EXCLUDED.amount_due,
		  amount_paid = EXCLUDED.amount_paid,
		  amount_remaining = EXCLUDED.amount_remaining,
		  subtotal = EXCLUDED.subtotal,
		  tax = EXCLUDED.tax,
		  total = EXCLUDED.total,
		  hosted_invoice_url = EXCLUDED.hosted_invoice_url,
		  invoice_pdf = EXCLUDED.invoice_pdf,
		  period_start = EXCLUDED.period_start,
		  period_end = EXCLUDED.period_end,
		  due_date = EXCLUDED.due_date,
		  paid_at = EXCLUDED.paid_at,
		  attempt_count = EXCLUDED.attempt_count,
		  next_payment_attempt = EXCLUDED.next_payment_attempt,
		  metadata = EXCLUDED.metadata,
		  stripe_event_created_at = EXCLUDED.stripe_event_created_at,
		  updated_at = NOW()
		WHERE EXCLUDED.stripe_event_created_at IS NOT NULL
		  AND (
		    stripe_invoices.stripe_event_created_at IS NULL
		    OR EXCLUDED.stripe_event_created_at > stripe_invoices.stripe_event_created_at
		    OR (EXCLUDED.stripe_event_created_at = stripe_invoices.stripe_event_created_at
		        AND (EXCLUDED.status = stripe_invoices.status
		             OR `+invoiceStatusRankSQL("EXCLUDED.status")+` > `+invoiceStatusRankSQL("stripe_invoices.status")+`
		             OR (`+invoiceStatusRankSQL("EXCLUDED.status")+` = `+invoiceStatusRankSQL("stripe_invoices.status")+`
		                 AND `+invoiceStatusRankSQL("stripe_invoices.status")+` < 2)))
		  )`,
		inv.ID, inv.TenantID, inv.StripeCustomerID, inv.StripeInvoiceID, inv.StripeSubscriptionID,
		inv.Status, currency, inv.AmountDue, inv.AmountPaid, inv.AmountRemaining, inv.Subtotal, inv.Tax, inv.Total,
		inv.HostedInvoiceURL, inv.InvoicePDF, inv.PeriodStart, inv.PeriodEnd, inv.DueDate, inv.PaidAt,
		inv.AttemptCount, inv.NextPaymentAttempt, jsonOrEmpty(inv.Metadata), inv.EventCreatedAt,
	)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.upsert_invoice_failed", "billing.repository.UpsertInvoice", "exec", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Payment Methods
// ---------------------------------------------------------------------------

// ListPaymentMethods returns the tenant's saved payment methods, the
// customer's invoice default first.
func (r *Repository) ListPaymentMethods(ctx context.Context, tenantID string) ([]types.StripePaymentMethod, error) {
	ctx = r.ReadCtx(ctx)
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT pm.id, pm.tenant_id::text, pm.stripe_customer_id, pm.stripe_payment_method_id,
		       pm.type, COALESCE(pm.card_brand, ''), COALESCE(pm.card_last4, ''),
		       COALESCE(pm.card_exp_month, 0), COALESCE(pm.card_exp_year, 0),
		       COALESCE(c.default_payment_method_id = pm.stripe_payment_method_id, false) AS is_default,
		       pm.metadata, pm.created_at, pm.updated_at
		  FROM stripe_payment_methods pm
		  LEFT JOIN stripe_customers c
		    ON c.tenant_id = pm.tenant_id AND c.stripe_customer_id = pm.stripe_customer_id AND c.deleted_at IS NULL
		 WHERE pm.tenant_id = $1 AND pm.deleted_at IS NULL
		 ORDER BY is_default DESC, pm.created_at DESC
		 LIMIT 100`, tenantID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.list_payment_methods_failed", "billing.repository.ListPaymentMethods", "query", err)
	}
	methods, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.StripePaymentMethod, error) {
		var pm types.StripePaymentMethod
		err := row.Scan(
			&pm.ID, &pm.TenantID, &pm.StripeCustomerID, &pm.StripePaymentMethodID,
			&pm.Type, &pm.CardBrand, &pm.CardLast4, &pm.CardExpMonth, &pm.CardExpYear,
			&pm.IsDefault, &pm.Metadata, &pm.CreatedAt, &pm.UpdatedAt,
		)
		return pm, err
	})
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.list_payment_methods_failed", "billing.repository.ListPaymentMethods", "scan", err)
	}
	return methods, nil
}

// UpsertPaymentMethod writes a payment method unless a newer event already did.
func (r *Repository) UpsertPaymentMethod(ctx context.Context, pm *types.StripePaymentMethod) error {
	if pm.ID == "" {
		pm.ID = uuid.NewString()
	}
	pmType := pm.Type
	if pmType == "" {
		pmType = "card"
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO stripe_payment_methods (
		  id, tenant_id, stripe_customer_id, stripe_payment_method_id,
		  type, card_brand, card_last4, card_exp_month, card_exp_year, metadata, stripe_event_created_at
		)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, 0), NULLIF($9, 0), $10::jsonb, $11)
		ON CONFLICT (tenant_id, stripe_payment_method_id) DO UPDATE SET
		  stripe_customer_id = EXCLUDED.stripe_customer_id,
		  type = EXCLUDED.type,
		  card_brand = EXCLUDED.card_brand,
		  card_last4 = EXCLUDED.card_last4,
		  card_exp_month = EXCLUDED.card_exp_month,
		  card_exp_year = EXCLUDED.card_exp_year,
		  metadata = EXCLUDED.metadata,
		  stripe_event_created_at = EXCLUDED.stripe_event_created_at,
		  deleted_at = NULL,
		  updated_at = NOW()
		WHERE EXCLUDED.stripe_event_created_at IS NOT NULL
		  AND (stripe_payment_methods.stripe_event_created_at IS NULL
		       OR EXCLUDED.stripe_event_created_at > stripe_payment_methods.stripe_event_created_at
		       OR (stripe_payment_methods.deleted_at IS NULL
		           AND EXCLUDED.stripe_event_created_at = stripe_payment_methods.stripe_event_created_at))`,
		pm.ID, pm.TenantID, pm.StripeCustomerID, pm.StripePaymentMethodID,
		pmType, pm.CardBrand, pm.CardLast4, pm.CardExpMonth, pm.CardExpYear, jsonOrEmpty(pm.Metadata), pm.EventCreatedAt,
	)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.upsert_payment_method_failed", "billing.repository.UpsertPaymentMethod", "exec", err)
	}
	return nil
}

// SoftDeletePaymentMethod records a detach even when its attach arrives later.
func (r *Repository) SoftDeletePaymentMethod(ctx context.Context, tenantID, stripePaymentMethodID string, eventAt *time.Time) error {
	if eventAt == nil {
		return fmt.Errorf("payment method detach requires an event timestamp")
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO stripe_payment_methods (
		  id, tenant_id, stripe_customer_id, stripe_payment_method_id,
		  stripe_event_created_at, deleted_at
		)
		VALUES ($1, $2, '', $3, $4, NOW())
		ON CONFLICT (tenant_id, stripe_payment_method_id) DO UPDATE SET
		  stripe_event_created_at = EXCLUDED.stripe_event_created_at,
		  deleted_at = NOW(),
		  updated_at = NOW()
		WHERE stripe_payment_methods.stripe_event_created_at IS NULL
		   OR EXCLUDED.stripe_event_created_at >= stripe_payment_methods.stripe_event_created_at`,
		uuid.NewString(), tenantID, stripePaymentMethodID, eventAt)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.soft_delete_payment_method_failed", "billing.repository.SoftDeletePaymentMethod", "exec", err)
	}
	return nil
}

// Stripe does not order webhook deliveries, and several events for one object
// often share a created second (subscription.created as incomplete, then
// .updated as active). On such a tie a row may only move forward through these
// ranks, so a late event cannot regress the state or revive a terminal row.

func subscriptionStatusRankSQL(col string) string {
	return `(CASE ` + col + ` WHEN 'incomplete' THEN 0 WHEN 'trialing' THEN 1
		WHEN 'active' THEN 2 WHEN 'past_due' THEN 2 WHEN 'unpaid' THEN 2 WHEN 'paused' THEN 2
		WHEN 'canceled' THEN 3 WHEN 'incomplete_expired' THEN 3 ELSE 1 END)`
}

func invoiceStatusRankSQL(col string) string {
	return `(CASE ` + col + ` WHEN 'draft' THEN 0 WHEN 'open' THEN 1
		WHEN 'paid' THEN 2 WHEN 'void' THEN 2 WHEN 'uncollectible' THEN 2 ELSE 1 END)`
}
