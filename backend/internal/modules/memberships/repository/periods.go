// Package repository stores the paid periods of memberships.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Period is one paid period of a member (membership_periods). StartsOn and
// EndsOn are its first and last day. The prior fields are the member as it was
// just before the period started.
type Period struct {
	ID         string
	MemberID   string
	TierID     string
	Months     int
	StartsOn   time.Time
	EndsOn     time.Time
	Price      float64
	Credited   float64
	InvoiceID  string
	RequestKey string
	Prior      Prior
	StartedAt  *time.Time
	ReversedAt *time.Time
	ReversedBy string
	CreatedAt  time.Time
}

// Prior is what a period changed on its member.
type Prior struct {
	Status    string
	TierID    string
	ExpiresAt *time.Time
}

// Running reports a period that counts: started, and not taken back.
func (p Period) Running() bool { return p.StartedAt != nil && p.ReversedAt == nil }

// Periods stores periods in the scope's tenant and company.
type Periods struct{ pool db.Pool }

// NewPeriods returns the store.
func NewPeriods(pool db.Pool) *Periods { return &Periods{pool: pool} }

const periodColumns = `id, member_id, membership_tier_id, months, starts_on, ends_on, price::float8, credited::float8,
	COALESCE(invoice_id, ''), COALESCE(request_key, ''), prior_status, COALESCE(prior_tier_id, ''), prior_expires_at,
	started_at, reversed_at, COALESCE(reversed_ref, ''), created_at`

func scanPeriod(row pgx.CollectableRow) (Period, error) {
	var p Period
	err := row.Scan(&p.ID, &p.MemberID, &p.TierID, &p.Months, &p.StartsOn, &p.EndsOn, &p.Price, &p.Credited,
		&p.InvoiceID, &p.RequestKey, &p.Prior.Status, &p.Prior.TierID, &p.Prior.ExpiresAt,
		&p.StartedAt, &p.ReversedAt, &p.ReversedBy, &p.CreatedAt)
	return p, err
}

func (r *Periods) query(ctx context.Context, where string, args ...any) ([]Period, error) {
	scope := tenant.FromContext(ctx)
	rows, err := postgres.Querier(ctx, r.pool).Query(ctx,
		`SELECT `+periodColumns+` FROM membership_periods WHERE tenant_id = $1::uuid AND company_id = $2 AND `+where,
		append([]any{scope.TenantID, scope.CompanyID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("read membership periods: %w", err)
	}
	out, err := pgx.CollectRows(rows, scanPeriod)
	if err != nil {
		return nil, fmt.Errorf("read membership periods: %w", err)
	}
	return out, nil
}

func (r *Periods) one(ctx context.Context, where string, args ...any) (*Period, error) {
	rows, err := r.query(ctx, where, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// ByID returns a period, or nil when this company has none with that id.
func (r *Periods) ByID(ctx context.Context, id string) (*Period, error) {
	return r.one(ctx, `id = $3`, id)
}

// ByRequest returns the period a request with this key sold, or nil.
func (r *Periods) ByRequest(ctx context.Context, key string) (*Period, error) {
	return r.one(ctx, `request_key = $3`, key)
}

// OfInvoice lists the periods an invoice billed.
func (r *Periods) OfInvoice(ctx context.Context, invoiceID string) ([]Period, error) {
	return r.query(ctx, `invoice_id = $3 ORDER BY id`, invoiceID)
}

// OfMember lists a member's periods, the first one first.
func (r *Periods) OfMember(ctx context.Context, memberID string) ([]Period, error) {
	return r.query(ctx, `member_id = $3 ORDER BY starts_on, created_at, id`, memberID)
}

// Insert writes a sold period. The database refuses a second one with the same
// request key.
func (r *Periods) Insert(ctx context.Context, p Period) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		INSERT INTO membership_periods (id, tenant_id, company_id, member_id, membership_tier_id, months,
			starts_on, ends_on, price, request_key, prior_status, prior_tier_id, prior_expires_at, created_by_id)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7::date, $8::date, $9, NULLIF($10, ''), $11, NULLIF($12, ''), $13, NULLIF($14, ''))`,
		p.ID, scope.TenantID, scope.CompanyID, p.MemberID, p.TierID, p.Months,
		p.StartsOn.Format(time.DateOnly), p.EndsOn.Format(time.DateOnly), p.Price, p.RequestKey,
		p.Prior.Status, p.Prior.TierID, p.Prior.ExpiresAt, scope.UserID)
	if err != nil {
		return fmt.Errorf("record the membership period: %w", err)
	}
	return nil
}

// Save stores where a period stands: its days, its invoice, what the member
// was before, and whether it started or was taken back.
func (r *Periods) Save(ctx context.Context, p Period) error {
	scope := tenant.FromContext(ctx)
	tag, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		UPDATE membership_periods
		SET starts_on = $4::date, ends_on = $5::date, invoice_id = NULLIF($6, ''), price = $7, credited = $8,
			prior_status = $9, prior_tier_id = NULLIF($10, ''), prior_expires_at = $11,
			started_at = $12, reversed_at = $13, reversed_ref = NULLIF($14, ''), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`,
		scope.TenantID, scope.CompanyID, p.ID, p.StartsOn.Format(time.DateOnly), p.EndsOn.Format(time.DateOnly),
		p.InvoiceID, p.Price, p.Credited, p.Prior.Status, p.Prior.TierID, p.Prior.ExpiresAt,
		p.StartedAt, p.ReversedAt, p.ReversedBy)
	if err != nil {
		return fmt.Errorf("save the membership period: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("save the membership period: no such period")
	}
	return nil
}

// LockSale makes selling a customer a membership one at a time, until the
// transaction ends: two people at two counters must not enrol them twice.
func (r *Periods) LockSale(ctx context.Context, customerID string) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('membership-sale:' || $1::text || ':' || $2::text || ':' || $3::text, 0))`,
		scope.TenantID, scope.CompanyID, customerID)
	if err != nil {
		return fmt.Errorf("lock the membership sale: %w", err)
	}
	return nil
}
