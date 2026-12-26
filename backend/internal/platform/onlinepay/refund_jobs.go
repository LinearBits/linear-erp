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
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RefundJob status values.
const (
	RefundJobPending = "pending"
	RefundJobDone    = "done"
	RefundJobFailed  = "failed"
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
	amount::text, currency, refund_key, status, provider_refund_id, problem, attempts, created_at, updated_at`

func scanRefundJob(row pgx.Row) (*RefundJob, error) {
	var j RefundJob
	var amount string
	if err := row.Scan(
		&j.ID, &j.Purpose, &j.ReferenceID, &j.SaleID, &j.ReturnID,
		&amount, &j.Currency, &j.RefundKey, &j.Status, &j.ProviderRefundID, &j.Problem,
		&j.Attempts, &j.CreatedAt, &j.UpdatedAt,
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

// ListRefundJobs lists refund jobs for the caller's company, newest first.
func (s *Service) ListRefundJobs(ctx context.Context, status string) ([]RefundJob, error) {
	if s == nil || s.pool == nil {
		return []RefundJob{}, nil
	}
	scope := tenant.FromContext(ctx)
	status = strings.TrimSpace(status)
	rows, err := db.Querier(ctx, s.pool).Query(ctx, `SELECT `+refundJobColumns+`
		FROM online_payment_refund_jobs
		WHERE tenant_id = $1 AND company_id = $2 AND ($3 = '' OR status = $3)
		ORDER BY created_at DESC, id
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
// database transaction.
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
	scope := tenant.FromContext(ctx)
	job, err := scanRefundJob(db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT `+refundJobColumns+`
		FROM online_payment_refund_jobs
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id))
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, apperr.NotFound("RefundJob", id)
	}
	if job.Status == RefundJobDone {
		return job, nil
	}
	return s.executeRefundJob(ctx, job)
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

func (s *Service) executeRefundJob(ctx context.Context, job *RefundJob) (*RefundJob, error) {
	scope := tenant.FromContext(ctx)
	back, refundErr := s.Refund(ctx, RefundOrder{
		Purpose:     job.Purpose,
		ReferenceID: job.ReferenceID,
		Key:         job.RefundKey,
		Amount:      job.Amount,
	})
	if refundErr != nil {
		problem := "The refund could not be made. Try again in a minute."
		var rp *RefundProblem
		if errors.As(refundErr, &rp) {
			problem = rp.Staff
		}
		updated, err := scanRefundJob(db.Querier(ctx, s.pool).QueryRow(ctx, `UPDATE online_payment_refund_jobs
			SET status = 'failed', problem = $4, attempts = attempts + 1, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3
			RETURNING `+refundJobColumns, scope.TenantID, scope.CompanyID, job.ID, problem))
		if err != nil {
			return nil, err
		}
		return updated, refundErr
	}
	s.mu.RLock()
	onDone := s.refundJobDone
	s.mu.RUnlock()
	if onDone != nil && back != nil {
		if settleErr := onDone(ctx, *job, *back); settleErr != nil {
			problem := "The money went back to the customer's card, but settling the return record failed: " + apperr.ClientMessage(settleErr)
			updated, uErr := scanRefundJob(db.Querier(ctx, s.pool).QueryRow(ctx, `UPDATE online_payment_refund_jobs
				SET status = 'failed', provider_refund_id = $4, problem = $5, attempts = attempts + 1, updated_at = now()
				WHERE tenant_id = $1 AND company_id = $2 AND id = $3
				RETURNING `+refundJobColumns, scope.TenantID, scope.CompanyID, job.ID, back.ProviderRefundID, problem))
			if uErr != nil {
				return nil, uErr
			}
			return updated, settleErr
		}
	}
	updated, err := scanRefundJob(db.Querier(ctx, s.pool).QueryRow(ctx, `UPDATE online_payment_refund_jobs
		SET status = 'done', provider_refund_id = $4, problem = '', attempts = attempts + 1, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3
		RETURNING `+refundJobColumns, scope.TenantID, scope.CompanyID, job.ID, back.ProviderRefundID))
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// ProcessRefundJobs processes pending refund jobs and failed jobs past their
// retry backoff. Callers scanning across tenants must pass a context opened via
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
	rows, err := pool.Query(ctx, `SELECT tenant_id::text, company_id, `+refundJobColumns+`
		FROM online_payment_refund_jobs
		WHERE status = 'pending' OR (status = 'failed' AND updated_at < now() - interval '5 minutes')
		ORDER BY created_at
		LIMIT 100`)
	if err != nil {
		return fmt.Errorf("onlinepay: list due refund jobs: %w", err)
	}
	type due struct {
		tenantID, companyID string
		job                 RefundJob
	}
	var list []due
	for rows.Next() {
		var d due
		var amount string
		if err := rows.Scan(
			&d.tenantID, &d.companyID,
			&d.job.ID, &d.job.Purpose, &d.job.ReferenceID, &d.job.SaleID, &d.job.ReturnID,
			&amount, &d.job.Currency, &d.job.RefundKey, &d.job.Status, &d.job.ProviderRefundID,
			&d.job.Problem, &d.job.Attempts, &d.job.CreatedAt, &d.job.UpdatedAt,
		); err != nil {
			rows.Close()
			return err
		}
		if d.job.Amount, err = decimal.NewFromString(amount); err != nil {
			rows.Close()
			return err
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: d.tenantID, CompanyID: d.companyID})
		if _, err := s.executeRefundJob(scoped, &d.job); err != nil {
			logging.InfraEvent(scoped, slog.LevelWarn, "onlinepay.refund_job_failed",
				slog.String("job_id", d.job.ID), slog.String("reference_id", d.job.ReferenceID), logging.ErrorAttr(err))
		}
	}
	return nil
}
