package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RefundJob status values.
const (
	RefundJobPending   = "pending"
	RefundJobRunning   = "running"
	RefundJobDone      = "done"
	RefundJobFailed    = "failed"
	RefundJobCancelled = "cancelled"
)

const (
	// refundJobClaim is how long one run keeps a job. A run is stopped before
	// that, so whoever takes the job over does not run it beside the first.
	refundJobClaim   = 10 * time.Minute
	refundJobRunTime = refundJobClaim - 2*time.Minute
	// A failed job is tried again after refundJobBackoff, then after twice as
	// long each time. After refundJobTries, almost two days, it waits for a
	// person: Stripe repeats its first answer to the same refund for a day.
	refundJobBackoff = 5 * time.Minute
	refundJobTries   = 10
	refundJobBatch   = 100
)

// RefundJob is a durable request to issue a card refund outside the database
// transaction that created it (for example, a POS return of a prepaid order).
type RefundJob struct {
	ID               string          `json:"id"`
	Purpose          string          `json:"purpose"`
	ReferenceID      string          `json:"reference_id"`
	SaleID           string          `json:"sale_id,omitempty"`
	ReturnID         string          `json:"return_id,omitempty"`
	Amount           decimal.Decimal `json:"amount"`
	Currency         string          `json:"currency"`
	RefundKey        string          `json:"refund_key"`
	Status           string          `json:"status"`
	ProviderRefundID string          `json:"provider_refund_id,omitempty"`
	Problem          string          `json:"problem,omitempty"`
	Attempts         int             `json:"attempts"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
	// NextTryAt is when a failed refund is tried again by itself; nil when it
	// waits for a person.
	NextTryAt *time.Time `json:"next_try_at,omitempty"`
}

// EnqueueRefundJob records a refund job in the caller's transaction. Repeating
// the same refund_key inside the same company is a no-op.
func EnqueueRefundJob(ctx context.Context, q db.DBTX, job RefundJob) error {
	if q == nil {
		return errors.New("onlinepay: refund job queue requires a database handle")
	}
	job.Purpose = strings.TrimSpace(job.Purpose)
	job.ReferenceID = strings.TrimSpace(job.ReferenceID)
	job.Currency = strings.ToUpper(strings.TrimSpace(job.Currency))
	job.RefundKey = strings.TrimSpace(job.RefundKey)
	if job.Purpose == "" || job.ReferenceID == "" || job.Currency == "" || job.RefundKey == "" || !job.Amount.IsPositive() {
		return errors.New("onlinepay: refund job needs purpose, reference_id, currency, refund_key, and positive amount")
	}
	scope := tenant.FromContext(ctx)
	_, err := q.Exec(ctx, `INSERT INTO online_payment_refund_jobs (
			tenant_id, company_id, purpose, reference_id, sale_id, return_id, amount, currency, refund_key, status
		) VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), $7::numeric, $8, $9, 'pending')
		ON CONFLICT (tenant_id, company_id, refund_key) DO NOTHING`,
		scope.TenantID, scope.CompanyID, job.Purpose, job.ReferenceID,
		strings.TrimSpace(job.SaleID), strings.TrimSpace(job.ReturnID),
		job.Amount.String(), job.Currency, job.RefundKey)
	if err != nil {
		return fmt.Errorf("onlinepay: enqueue refund job: %w", err)
	}
	return nil
}

const refundJobColumns = `id, purpose, reference_id, COALESCE(sale_id, ''), COALESCE(return_id, ''),
	amount::text, currency, refund_key, status, provider_refund_id, problem, attempts, created_at, updated_at,
	CASE WHEN status = 'failed' THEN due_at END`

func scanRefundJob(row pgx.Row) (*RefundJob, error) {
	var j RefundJob
	var amount string
	if err := row.Scan(
		&j.ID, &j.Purpose, &j.ReferenceID, &j.SaleID, &j.ReturnID,
		&amount, &j.Currency, &j.RefundKey, &j.Status, &j.ProviderRefundID, &j.Problem,
		&j.Attempts, &j.CreatedAt, &j.UpdatedAt, &j.NextTryAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil //nolint:nilnil // Missing job is a normal answer.
		}
		return nil, fmt.Errorf("onlinepay: scan refund job: %w", err)
	}
	var err error
	if j.Amount, err = decimal.NewFromString(amount); err != nil {
		return nil, fmt.Errorf("onlinepay: parse refund job amount: %w", err)
	}
	return &j, nil
}

// ListRefundJobs lists refund jobs for the caller's company: those that are not
// over yet, then the others, newest first.
func (s *Service) ListRefundJobs(ctx context.Context, status string) ([]RefundJob, error) {
	if s == nil || s.pool == nil {
		return []RefundJob{}, nil
	}
	scope := tenant.FromContext(ctx)
	status = strings.TrimSpace(status)
	rows, err := db.Querier(ctx, s.pool).Query(ctx, `SELECT `+refundJobColumns+`
		FROM online_payment_refund_jobs
		WHERE tenant_id = $1 AND company_id = $2 AND ($3 = '' OR status = $3)
		ORDER BY status IN ('done', 'cancelled'), created_at DESC, id
		LIMIT 100`, scope.TenantID, scope.CompanyID, status)
	if err != nil {
		return nil, fmt.Errorf("onlinepay: list refund jobs: %w", err)
	}
	defer rows.Close()
	out := []RefundJob{}
	for rows.Next() {
		j, err := scanRefundJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *j)
	}
	return out, rows.Err()
}

// RetryRefundJob runs one pending or failed refund job immediately outside any
// database transaction. One that is running, or was given back by hand, is
// refused.
func (s *Service) RetryRefundJob(ctx context.Context, id string) (*RefundJob, error) {
	if s == nil || s.pool == nil {
		return nil, apperr.ServiceUnavailable("Online payments are not set up on this server.")
	}
	if db.TxFromContext(ctx) != nil {
		return nil, errInsideTx
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	job, err := s.claimRefundJob(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if job != nil {
		return s.executeRefundJob(ctx, job)
	}
	scope := tenant.FromContext(ctx)
	job, err = scanRefundJob(db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT `+refundJobColumns+`
		FROM online_payment_refund_jobs
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id))
	switch {
	case err != nil:
		return nil, err
	case job == nil:
		return nil, apperr.NotFound("RefundJob", id)
	case job.Status == RefundJobDone:
		return job, nil
	case job.Status == RefundJobCancelled:
		return nil, apperr.Conflict("This refund was given back by hand, so it is not sent to the card.")
	default:
		return nil, apperr.Conflict("This refund is being sent right now. Look again in a minute.")
	}
}

// claimRefundJob takes a job for one run, or answers nil when somebody else has
// it, it is over or, with dueOnly, its time has not come. A claim whose holder
// died runs out and can be taken again.
func (s *Service) claimRefundJob(ctx context.Context, id string, dueOnly bool) (*RefundJob, error) {
	scope := tenant.FromContext(ctx)
	var job *RefundJob
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		job = nil
		// A server of an older version marks a return's refund as given back by
		// hand without ending its card refund.
		ended, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE online_payment_refund_jobs j
			SET status = 'cancelled', due_at = NULL, updated_at = now()
			WHERE j.tenant_id = $1 AND j.company_id = $2 AND j.id = $3 AND j.provider_refund_id = ''
				AND (j.status IN ('pending', 'failed') OR (j.status = 'running' AND j.due_at <= now()))
				AND EXISTS (SELECT 1 FROM payments p WHERE p.tenant_id = j.tenant_id AND p.company_id = j.company_id
					AND p.reference_type = 'sale' AND p.reference_id = j.sale_id AND p.payment_method = $4
					AND p.refund_status = 'manual' AND p.raw_payload ->> 'return_id' = j.return_id)`,
			scope.TenantID, scope.CompanyID, id, plugincaps.PrepaidOrderTender)
		if err != nil || ended.RowsAffected() > 0 {
			return err
		}
		job, err = scanRefundJob(db.Querier(ctx, s.pool).QueryRow(ctx, `UPDATE online_payment_refund_jobs
			SET status = 'running', attempts = attempts + 1, due_at = now() + $4::interval, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3
				AND (status IN ('pending', 'failed') OR (status = 'running' AND due_at <= now()))
				AND (NOT $5::boolean OR due_at <= now())
			RETURNING `+refundJobColumns, scope.TenantID, scope.CompanyID, id, refundJobClaim, dueOnly))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("onlinepay: take a refund job: %w", err)
	}
	return job, nil
}

// OnRefundJobDone registers a callback invoked after a queued refund job's
// provider call succeeds and before the job is marked done, allowing owning
// modules to settle pending refund payments and update order totals.
func (s *Service) OnRefundJobDone(fn func(context.Context, RefundJob, Refunded) error) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.refundJobDone = fn
	s.mu.Unlock()
}

// executeRefundJob runs a claimed job.
func (s *Service) executeRefundJob(ctx context.Context, job *RefundJob) (*RefundJob, error) {
	runCtx, cancel := context.WithTimeout(ctx, refundJobRunTime)
	defer cancel()
	back, err := s.Refund(runCtx, RefundOrder{
		Purpose:     job.Purpose,
		ReferenceID: job.ReferenceID,
		Key:         job.RefundKey,
		Amount:      job.Amount,
	})
	if err != nil {
		problem := "The refund could not be made. Try again in a minute."
		var rp *RefundProblem
		if errors.As(err, &rp) {
			problem = rp.Staff
		}
		return s.endRefundJob(ctx, job, RefundJobFailed, "", problem, err)
	}
	// Asked again for a refund that was made, the provider is not named twice.
	if back.ProviderRefundID == "" {
		back.ProviderRefundID = job.ProviderRefundID
	}
	s.mu.RLock()
	onDone := s.refundJobDone
	s.mu.RUnlock()
	if onDone != nil {
		if err := onDone(runCtx, *job, *back); err != nil {
			problem := "The money went back to the customer's card, but settling the return record failed: " + apperr.ClientMessage(err)
			return s.endRefundJob(ctx, job, RefundJobFailed, back.ProviderRefundID, problem, err)
		}
	}
	return s.endRefundJob(ctx, job, RefundJobDone, back.ProviderRefundID, "", nil)
}

// endRefundJob notes how a run went, also when its caller has left, and answers
// with cause. A job that was taken over meanwhile is left to its new holder.
func (s *Service) endRefundJob(ctx context.Context, job *RefundJob, status, providerRefundID, problem string, cause error) (*RefundJob, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var wait *time.Duration
	if status == RefundJobFailed && job.Attempts < refundJobTries {
		next := refundJobBackoff << (job.Attempts - 1)
		wait = &next
	}
	scope := tenant.FromContext(ctx)
	updated, err := scanRefundJob(db.Querier(ctx, s.pool).QueryRow(ctx, `UPDATE online_payment_refund_jobs
		SET status = $4, provider_refund_id = COALESCE(NULLIF($5, ''), provider_refund_id), problem = $6,
			due_at = now() + $7::interval, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND status = 'running' AND attempts = $8
		RETURNING `+refundJobColumns, scope.TenantID, scope.CompanyID, job.ID, status, providerRefundID, problem, wait, job.Attempts))
	if err != nil {
		return nil, errors.Join(err, cause)
	}
	if updated == nil && cause == nil {
		cause = apperr.Conflict("This refund is being sent right now. Look again in a minute.")
	}
	return updated, cause
}

// ProcessRefundJobs processes the refund jobs whose time has come, the longest
// due first, so that jobs that keep failing do not hold up the others. Callers scanning across tenants must pass a context opened via
// tenant.BypassContext (from an allowlisted sweeper); a tenant-scoped context
// restricts processing to that tenant via RLS. Must be called outside any DB
// transaction.
func (s *Service) ProcessRefundJobs(ctx context.Context, pool db.Pool) error {
	if s == nil || pool == nil {
		return nil
	}
	if db.TxFromContext(ctx) != nil {
		return errInsideTx
	}
	rows, err := pool.Query(ctx, `SELECT tenant_id::text, company_id, id FROM online_payment_refund_jobs
		WHERE status IN ('pending', 'running', 'failed') AND due_at <= now()
		ORDER BY due_at, id LIMIT $1`, refundJobBatch)
	if err != nil {
		return fmt.Errorf("onlinepay: list due refund jobs: %w", err)
	}
	type due struct{ tenantID, companyID, id string }
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (due, error) {
		var d due
		err := row.Scan(&d.tenantID, &d.companyID, &d.id)
		return d, err
	})
	if err != nil {
		return fmt.Errorf("onlinepay: list due refund jobs: %w", err)
	}
	for _, d := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: d.tenantID, CompanyID: d.companyID})
		job, err := s.claimRefundJob(scoped, d.id, true)
		if err == nil && job != nil {
			_, err = s.executeRefundJob(scoped, job)
		}
		if err != nil {
			logging.InfraEvent(scoped, slog.LevelWarn, "onlinepay.refund_job_failed",
				slog.String("job_id", d.id), logging.ErrorAttr(err))
		}
	}
	return nil
}

// Where the card refund of a return stands, for whoever would give the money
// back another way.
const (
	CardRefundSending = "sending" // on its way, or about to be
	CardRefundSent    = "sent"    // the money, or a part of it, is back on the card
	CardRefundUnsure  = "unsure"  // asked for, and nobody heard whether it went back
	CardRefundRefused = "refused" // certainly not made
	cardRefundOver    = "over"    // given back by hand
)

// CardRefund is the queued card refund of a return.
type CardRefund struct {
	Standing string
	Problem  string
}

// The refunds of a job are the one its key names, or one per payment when it
// takes several.
const cardRefundSQL = `SELECT j.id, COALESCE(j.return_id, ''), j.problem, CASE
		WHEN j.status = 'cancelled' THEN '` + cardRefundOver + `'
		WHEN j.status IN ('pending', 'running') THEN '` + CardRefundSending + `'
		WHEN j.status = 'done' OR j.provider_refund_id <> '' OR EXISTS (SELECT 1 FROM online_payment_refunds r
			WHERE r.tenant_id = j.tenant_id AND r.company_id = j.company_id AND r.status = 'done'
				AND (r.refund_key = j.refund_key OR starts_with(r.refund_key, j.refund_key || ':'))) THEN '` + CardRefundSent + `'
		WHEN EXISTS (SELECT 1 FROM online_payment_refunds r
			WHERE r.tenant_id = j.tenant_id AND r.company_id = j.company_id AND r.status = 'asked'
				AND (r.refund_key = j.refund_key OR starts_with(r.refund_key, j.refund_key || ':'))) THEN '` + CardRefundUnsure + `'
		ELSE '` + CardRefundRefused + `' END
	FROM online_payment_refund_jobs j
	WHERE j.tenant_id = $1 AND j.company_id = $2 AND j.return_id = ANY($3)`

type cardRefundRow struct {
	jobID, returnID string
	CardRefund
}

func cardRefunds(ctx context.Context, q db.DBTX, returnIDs []string, lock string) ([]cardRefundRow, error) {
	scope := tenant.FromContext(ctx)
	rows, err := q.Query(ctx, cardRefundSQL+lock, scope.TenantID, scope.CompanyID, returnIDs)
	if err != nil {
		return nil, fmt.Errorf("onlinepay: read the card refunds of returns: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (cardRefundRow, error) {
		var r cardRefundRow
		err := row.Scan(&r.jobID, &r.returnID, &r.Problem, &r.Standing)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("onlinepay: read the card refunds of returns: %w", err)
	}
	return out, nil
}

// CardRefunds tells where the queued card refund of each return stands. A
// return without one is left out.
func CardRefunds(ctx context.Context, q db.DBTX, returnIDs []string) (map[string]CardRefund, error) {
	out := map[string]CardRefund{}
	if q == nil || len(returnIDs) == 0 {
		return out, nil
	}
	rows, err := cardRefunds(ctx, q, returnIDs, "")
	for _, r := range rows {
		if r.Standing != cardRefundOver {
			out[r.returnID] = r.CardRefund
		}
	}
	return out, err
}

// CancelCardRefund ends the queued card refund of a return in the caller's
// transaction, because its money is given back another way. It refuses while
// the card refund is under way, was made or may have been.
func CancelCardRefund(ctx context.Context, returnID string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return errors.New("onlinepay: ending a card refund needs the transaction that records the other one")
	}
	rows, err := cardRefunds(ctx, tx, []string{returnID}, " FOR UPDATE OF j")
	if err != nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	for _, r := range rows {
		switch r.Standing {
		case cardRefundOver:
			continue
		case CardRefundSending:
			return apperr.Conflict("The refund to the card is still being sent. Look again in a minute.")
		case CardRefundSent:
			return apperr.Conflict("This money already went back to the card. Press Retry refund under Settings > Online payments to finish the record.")
		case CardRefundUnsure:
			return apperr.Conflict("The payment service did not answer, so the money may already be on its way to the card. Press Retry refund under Settings > Online payments to find out.")
		}
		if _, err := tx.Exec(ctx, `UPDATE online_payment_refund_jobs SET status = 'cancelled', due_at = NULL, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, r.jobID); err != nil {
			return fmt.Errorf("onlinepay: end a card refund: %w", err)
		}
	}
	return nil
}
