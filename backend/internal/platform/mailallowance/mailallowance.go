// Package mailallowance counts the mails each workspace sends from the
// installation's own address and stops it at a number a day, so one workspace
// cannot get the address everybody shares blocked.
package mailallowance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Allowance is a number of mails a day (UTC) for each workspace.
type Allowance struct {
	pool   db.Pool
	perDay int
	now    func() time.Time
}

// New returns the allowance of perDay mails; 0 is no limit, which is nil.
func New(pool db.Pool, perDay int) *Allowance {
	if perDay <= 0 {
		return nil
	}
	return &Allowance{pool: pool, perDay: perDay, now: time.Now}
}

// Take implements email.Allowance. It works outside the caller's transaction:
// a mail that left stays counted when that is undone, and other senders do not
// wait for it. Mail of no workspace is the installation's own.
func (a *Allowance) Take(ctx context.Context, mails int) error {
	_, err := a.TakeDay(ctx, mails)
	return err
}

// TakeDay counts mails against the current UTC day and returns that exact day
// so GiveBackDay refunds the period that was charged even across midnight.
func (a *Allowance) TakeDay(ctx context.Context, mails int) (time.Time, error) {
	workspace := tenant.FromContext(ctx).TenantID
	if a == nil || workspace == "" {
		return time.Time{}, nil
	}
	day := a.now().UTC().Truncate(24 * time.Hour)
	err := a.count(ctx, `
		INSERT INTO workspace_mail_days AS d (tenant_id, day, sent) SELECT $1, $2::date, $3::int WHERE $3::int <= $4::int
		ON CONFLICT (tenant_id, day) DO UPDATE SET sent = d.sent + EXCLUDED.sent WHERE d.sent + EXCLUDED.sent <= $4::int
		RETURNING sent`, workspace, day, mails, a.perDay)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, &email.Refusal{
			Reason: fmt.Sprintf("Your workspace reached the %d emails it may send in a day from the shared address. Sending goes on after midnight UTC. To send more, set up your own mail server in Settings, Company email.", a.perDay),
			Again:  day.Add(24 * time.Hour),
		}
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("count the mails of the workspace: %w", err)
	}
	return day, nil
}

// GiveBack implements email.Allowance.
func (a *Allowance) GiveBack(ctx context.Context, mails int) {
	if a == nil {
		return
	}
	a.GiveBackDay(ctx, a.now().UTC().Truncate(24*time.Hour), mails)
}

// GiveBackDay refunds mails from the exact UTC day returned by TakeDay.
func (a *Allowance) GiveBackDay(ctx context.Context, day time.Time, mails int) {
	workspace := tenant.FromContext(ctx).TenantID
	if a == nil || workspace == "" {
		return
	}
	if day.IsZero() {
		day = a.now()
	}
	day = day.UTC().Truncate(24 * time.Hour)
	if err := a.count(ctx, `UPDATE workspace_mail_days SET sent = GREATEST(sent - $3, 0) WHERE tenant_id = $1 AND day = $2::date RETURNING sent`,
		workspace, day, mails); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		logging.LogInfraFailure(ctx, "mailallowance.give_back_failed", "mailallowance.Allowance.GiveBack", "update", err)
	}
}

// count runs one statement on the workspace's count of the day. Senders at the
// same moment wait for each other's row, which the pool's repeatable read
// would refuse.
func (a *Allowance) count(ctx context.Context, sql string, args ...any) error {
	ctx = db.WithoutTx(ctx)
	tx, err := a.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var sent int
	if err := tx.QueryRow(ctx, sql, args...).Scan(&sent); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Purge deletes the counts of days before now less keep, of every workspace.
// The retention job runs it.
func Purge(ctx context.Context, pool db.Pool, now time.Time, keep time.Duration) error {
	if _, err := pool.Exec(ctx, `DELETE FROM workspace_mail_days WHERE day < $1::date`, now.Add(-keep).UTC()); err != nil {
		return fmt.Errorf("mailallowance: purge old days: %w", err)
	}
	return nil
}
