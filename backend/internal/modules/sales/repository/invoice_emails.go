package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// InvoiceEmails stores where each invoice's email to its customer stands, in
// the scope's tenant and company.
type InvoiceEmails struct {
	pool  db.Pool
	txMgr db.TxManager
}

// NewInvoiceEmails returns the store, or nil without a database.
func NewInvoiceEmails(pool db.Pool, txMgr db.TxManager) *InvoiceEmails {
	if pool == nil || txMgr == nil {
		return nil
	}
	return &InvoiceEmails{pool: pool, txMgr: txMgr}
}

// Queue asks for the invoice to be emailed, in the caller's transaction. An
// invoice that was queued or sent before is left as it is.
func (r *InvoiceEmails) Queue(ctx context.Context, invoiceID, notifyUserID string) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		INSERT INTO invoice_emails (tenant_id, company_id, invoice_id, notify_user_id)
		VALUES ($1::uuid, $2, $3, NULLIF($4, ''))
		ON CONFLICT (tenant_id, company_id, invoice_id) DO NOTHING`,
		scope.TenantID, scope.CompanyID, invoiceID, notifyUserID)
	if err != nil {
		return fmt.Errorf("queue invoice email: %w", err)
	}
	return nil
}

const invoiceEmailColumns = `invoice_id, state, COALESCE(sent_to, ''), sent_at, next_attempt_at, COALESCE(problem, ''),
	attempts, COALESCE(notify_user_id, '')`

func scanInvoiceEmail(row pgx.Row) (*types.InvoiceEmail, error) {
	var e types.InvoiceEmail
	err := row.Scan(&e.InvoiceID, &e.State, &e.SentTo, &e.SentAt, &e.NextAttemptAt, &e.Problem, &e.Attempts, &e.NotifyUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// Find returns the invoice's email, or nil when it was neither queued nor sent.
func (r *InvoiceEmails) Find(ctx context.Context, invoiceID string) (*types.InvoiceEmail, error) {
	scope := tenant.FromContext(ctx)
	return scanInvoiceEmail(postgres.Querier(ctx, r.pool).QueryRow(ctx, `
		SELECT `+invoiceEmailColumns+` FROM invoice_emails
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3`,
		scope.TenantID, scope.CompanyID, invoiceID))
}

// ClaimDue takes a queued email whose time has come for sending. It returns nil
// when somebody else has it.
func (r *InvoiceEmails) ClaimDue(ctx context.Context, invoiceID string) (*types.InvoiceEmail, error) {
	scope := tenant.FromContext(ctx)
	var claimed *types.InvoiceEmail
	err := db.WithReadCommittedTx(ctx, r.txMgr, func(ctx context.Context, _ db.Tx) error {
		var err error
		claimed, err = scanInvoiceEmail(postgres.Querier(ctx, r.pool).QueryRow(ctx, `
			UPDATE invoice_emails SET state = 'sending', attempts = attempts + 1, updated_at = now()
			WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3
				AND state = 'queued' AND next_attempt_at <= now()
			RETURNING `+invoiceEmailColumns, scope.TenantID, scope.CompanyID, invoiceID))
		return err
	})
	return claimed, err
}

// ClaimByHand takes the invoice's email for a person who sends it now, whatever
// came of it before. before is what it was (nil: nothing); ok is false while
// it is being sent.
func (r *InvoiceEmails) ClaimByHand(ctx context.Context, invoiceID string, staleAfter time.Duration) (before *types.InvoiceEmail, ok bool, err error) {
	scope := tenant.FromContext(ctx)
	err = db.WithReadCommittedTx(ctx, r.txMgr, func(ctx context.Context, _ db.Tx) error {
		q := postgres.Querier(ctx, r.pool)
		before, ok = nil, false
		tag, err := q.Exec(ctx, `
			INSERT INTO invoice_emails (tenant_id, company_id, invoice_id, state)
			VALUES ($1::uuid, $2, $3, 'sending')
			ON CONFLICT (tenant_id, company_id, invoice_id) DO NOTHING`, scope.TenantID, scope.CompanyID, invoiceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			ok = true
			return nil
		}
		before, err = scanInvoiceEmail(q.QueryRow(ctx, `
			SELECT `+invoiceEmailColumns+` FROM invoice_emails
			WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3
				AND (state <> 'sending' OR updated_at < now() - make_interval(secs => $4))
			FOR UPDATE`, scope.TenantID, scope.CompanyID, invoiceID, staleAfter.Seconds()))
		if err != nil || before == nil {
			return err
		}
		ok = true
		_, err = q.Exec(ctx, `
			UPDATE invoice_emails SET state = 'sending', updated_at = now()
			WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3`, scope.TenantID, scope.CompanyID, invoiceID)
		return err
	})
	return before, ok, err
}

// PutBack undoes ClaimByHand after a send that failed.
func (r *InvoiceEmails) PutBack(ctx context.Context, invoiceID string, before *types.InvoiceEmail) error {
	scope := tenant.FromContext(ctx)
	q := postgres.Querier(ctx, r.pool)
	if before == nil {
		_, err := q.Exec(ctx, `
			DELETE FROM invoice_emails
			WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND state = 'sending'`,
			scope.TenantID, scope.CompanyID, invoiceID)
		return err
	}
	_, err := q.Exec(ctx, `
		UPDATE invoice_emails SET state = $4, updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND state = 'sending'`,
		scope.TenantID, scope.CompanyID, invoiceID, before.State)
	return err
}

// MarkSent records who the email went to. problem, when set, says that it did
// not get to everybody it was for.
func (r *InvoiceEmails) MarkSent(ctx context.Context, invoiceID, to, problem string) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		UPDATE invoice_emails SET state = 'sent', sent_to = $4, sent_at = now(), problem = NULLIF($5, ''), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3`,
		scope.TenantID, scope.CompanyID, invoiceID, to, problem)
	return err
}

// Retry puts an email that could not be delivered back in the queue. reached is
// who has it already.
func (r *InvoiceEmails) Retry(ctx context.Context, invoiceID, problem, reached string, wait time.Duration) error {
	return r.putOff(ctx, invoiceID, problem, reached, `now() + make_interval(secs => $6)`, wait.Seconds())
}

// PutOff queues an email for when it is allowed to leave, which costs it no
// attempt.
func (r *InvoiceEmails) PutOff(ctx context.Context, invoiceID, problem, reached string, until time.Time) error {
	return r.putOff(ctx, invoiceID, problem, reached, `$6, attempts = attempts - 1`, until)
}

func (r *InvoiceEmails) putOff(ctx context.Context, invoiceID, problem, reached, next string, arg any) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		UPDATE invoice_emails SET state = 'queued', problem = $4, sent_to = NULLIF($5, ''), updated_at = now(),
			next_attempt_at = `+next+`
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND state = 'sending'`,
		scope.TenantID, scope.CompanyID, invoiceID, problem, reached, arg)
	return err
}

// Fail gives up on an email. staleAfter, when set, leaves one alone that was
// taken for sending more recently than that. It reports whether the email was
// given up now.
func (r *InvoiceEmails) Fail(ctx context.Context, invoiceID, problem string, staleAfter time.Duration) (bool, error) {
	scope := tenant.FromContext(ctx)
	tag, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		UPDATE invoice_emails SET state = 'failed', problem = $4, updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND state = 'sending'
			AND updated_at <= now() - make_interval(secs => $5)`,
		scope.TenantID, scope.CompanyID, invoiceID, problem, staleAfter.Seconds())
	return err == nil && tag.RowsAffected() > 0, err
}
