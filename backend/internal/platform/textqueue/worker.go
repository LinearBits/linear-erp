package textqueue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	pollInterval = 15 * time.Second
	batchSize    = 20
	parallel     = 4
	// claimLease is longer than any send takes: a row still in sending after it
	// belongs to a worker that died, and is sent again. Twilio takes no
	// idempotency key, so that one text can arrive twice.
	claimLease = 5 * time.Minute
)

// retryDelays are the waits after each failed attempt; after the last one the
// text has failed. A text is about something soon, so they are short.
var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

// Reasons a text failed, as the person who sent it reads them.
const (
	reasonExpired   = "It could not be sent in time."
	reasonNoAccount = "The company no longer has a text message account."
)

// Run sends due texts until ctx ends: at once when this process queued one,
// and on a timer for reminders, retries and texts queued by other replicas.
func (q *Queue) Run(ctx context.Context) {
	timer := time.NewTicker(pollInterval)
	defer timer.Stop()
	for {
		if _, err := q.DeliverDue(ctx); err != nil && ctx.Err() == nil {
			logging.LogInfraFailure(ctx, "textqueue.deliver_failed", "textqueue.Queue.Run", "deliver_due", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-q.wake:
		}
	}
}

// DeliverDue sends every text that is due now and returns how many it settled
// or put back.
func (q *Queue) DeliverDue(ctx context.Context) (int, error) {
	if q == nil || q.pool == nil || q.sender == nil {
		return 0, nil
	}
	handled := 0
	for ctx.Err() == nil {
		texts, err := q.claim(ctx)
		if err != nil {
			return handled, err
		}
		if len(texts) == 0 {
			return handled, nil
		}
		var (
			wg    sync.WaitGroup
			slots = make(chan struct{}, parallel)
		)
		for _, m := range texts {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				q.deliver(ctx, m)
			})
		}
		wg.Wait()
		handled += len(texts)
	}
	return handled, ctx.Err()
}

// claim marks a batch of due texts as being sent. The rows belong to every
// tenant, so it reads past row-level security; each one is then handled in the
// scope of its own tenant and company. The texts of a workspace or company
// that is closed wait until it is open again, and expire.
func (q *Queue) claim(ctx context.Context) ([]claimed, error) {
	bypass := tenant.BypassContext(ctx)
	now := q.now()
	var out []claimed
	err := q.tx.WithTx(bypass, func(ctx context.Context, _ db.Tx) error {
		out = nil
		rows, err := db.Querier(ctx, q.pool).Query(ctx, `WITH due AS MATERIALIZED (
				SELECT q.id FROM `+Table+` q
				JOIN tenants t ON t.id = q.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
				JOIN companies c ON c.id = q.company_id AND c.tenant_id = q.tenant_id AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
				WHERE (q.status = 'queued' AND q.send_at <= $1) OR (q.status = 'sending' AND q.claimed_at < $2)
				ORDER BY q.send_at
				LIMIT $3
				FOR UPDATE OF q SKIP LOCKED
			)
			UPDATE `+Table+` m SET status = 'sending', claimed_at = $1, attempts = m.attempts + 1, updated_at = now()
			FROM due WHERE m.id = due.id
			RETURNING m.id::text, m.tenant_id::text, m.company_id, m.dedupe_key, m.kind, m.entity_type, m.entity_id,
				m.recipient, m.attempts, m.body, m.expires_at`,
			now, now.Add(-claimLease), batchSize)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m claimed
			if err := rows.Scan(&m.ID, &m.TenantID, &m.CompanyID, &m.DedupeKey, &m.Kind, &m.EntityType, &m.EntityID,
				&m.To, &m.Attempts, &m.body, &m.expiresAt); err != nil {
				return err
			}
			m.claimedAt = now
			out = append(out, m)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("textqueue: claim texts: %w", err)
	}
	return out, nil
}

type claimed struct {
	Stored
	body      string
	expiresAt time.Time
	claimedAt time.Time
}

func (q *Queue) deliver(ctx context.Context, m claimed) {
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: m.TenantID, CompanyID: m.CompanyID, UserID: "system", Role: "system"})
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(ctx, "textqueue.deliver", p)
		}
	}()
	log := []any{slog.String("text_id", m.ID), slog.String("kind", m.Kind), slog.Int("attempt", m.Attempts)}
	fail := func(reason string) { q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: reason}, "") }
	passing := func(what string, err error) {
		logging.L(ctx).Warn("textqueue."+what, append(log, logging.ErrorAttr(err))...)
		q.retryLater(ctx, m, sms.ReasonUnreachable)
	}
	if q.now().After(m.expiresAt) {
		fail(reasonExpired)
		return
	}
	if handler := q.handler(m.Kind); handler.StillWanted != nil {
		wanted, err := handler.StillWanted(ctx, m.Stored)
		if err != nil {
			passing("still_wanted_failed", err)
			return
		}
		if !wanted {
			q.settle(ctx, m, Outcome{Status: StatusCancelled}, "")
			return
		}
	}
	sending, err := q.sender.Own(ctx)
	if errors.Is(err, companytext.ErrNoAccount) {
		fail(reasonNoAccount)
		return
	}
	if err != nil {
		passing("account_failed", err)
		return
	}
	stopped, err := q.sender.Stopped(ctx, m.To)
	if err != nil {
		passing("stop_list_failed", err)
		return
	}
	if stopped {
		fail(sms.ReasonStopped)
		return
	}
	type dayAccountant interface {
		TakeDay(ctx context.Context, perDay int) (time.Time, error)
		GiveBackDay(ctx context.Context, day time.Time)
	}
	var refusal *companytext.Refusal
	var chargedDay time.Time
	var takeErr error
	if acct, ok := q.sender.(dayAccountant); ok {
		chargedDay, takeErr = acct.TakeDay(ctx, sending.PerDay)
	} else {
		takeErr = q.sender.Take(ctx, sending.PerDay)
	}
	if errors.As(takeErr, &refusal) {
		q.postpone(ctx, m, *refusal)
		return
	} else if takeErr != nil {
		passing("count_failed", takeErr)
		return
	}
	messageID, err := q.sender.Send(ctx, sending.Account, m.To, m.body)
	if err == nil {
		logging.L(ctx).Info("textqueue.sent", log...)
		q.settle(ctx, m, Outcome{Status: StatusSent}, messageID)
		return
	}
	if ctx.Err() != nil {
		// Shutting down: the lease runs out and the next worker sends it.
		return
	}
	if acct, ok := q.sender.(dayAccountant); ok && !chargedDay.IsZero() {
		acct.GiveBackDay(ctx, chargedDay)
	} else {
		q.sender.GiveBack(ctx)
	}
	switch problem := sms.ProblemOf(err); problem {
	case sms.ProblemPassing:
		passing("attempt_failed", err)
	case sms.ProblemStopped:
		if err := q.sender.Stop(ctx, m.To, companytext.StopByProvider); err != nil {
			logging.L(ctx).Warn("textqueue.stop_not_kept", append(log, logging.ErrorAttr(err))...)
		}
		fail(sms.ReasonStopped)
	default:
		logging.L(ctx).Warn("textqueue.refused", append(log, logging.ErrorAttr(err))...)
		fail(sms.Reason(err))
	}
}

// retryLater queues the text for its next attempt, or fails it after the last
// one or when the next one would come too late.
func (q *Queue) retryLater(ctx context.Context, m claimed, reason string) {
	now := q.now()
	if m.Attempts > len(retryDelays) || now.Add(retryDelays[m.Attempts-1]).After(m.expiresAt) {
		q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: reason}, "")
		return
	}
	if _, err := q.pool.Exec(ctx, `UPDATE `+Table+`
		SET status = 'queued', send_at = $3, error = $4, claimed_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'sending' AND claimed_at = $2`,
		m.ID, m.claimedAt, now.Add(retryDelays[m.Attempts-1]), reason); err != nil {
		logging.LogInfraFailure(ctx, "textqueue.requeue_failed", "textqueue.Queue.retryLater", "update", err)
	}
}

// postpone queues the text for when the company may send again, which costs
// it no attempt, or fails it when that is too late.
func (q *Queue) postpone(ctx context.Context, m claimed, refusal companytext.Refusal) {
	if refusal.Again.IsZero() || refusal.Again.After(m.expiresAt) {
		q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: refusal.Reason}, "")
		return
	}
	// Never due at once again: the worker would claim it in a loop.
	again := refusal.Again
	if least := q.now().Add(time.Minute); again.Before(least) {
		again = least
	}
	if _, err := q.pool.Exec(ctx, `UPDATE `+Table+`
		SET status = 'queued', send_at = $3, error = $4, attempts = attempts - 1, claimed_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'sending' AND claimed_at = $2`,
		m.ID, m.claimedAt, again, refusal.Reason); err != nil {
		logging.LogInfraFailure(ctx, "textqueue.requeue_failed", "textqueue.Queue.postpone", "update", err)
	}
}

// errClaimLost stops settle when another worker took the text over.
var errClaimLost = errors.New("textqueue: the claim ran out")

func (q *Queue) settle(ctx context.Context, m claimed, outcome Outcome, messageID string) {
	outcome.At = q.now()
	// The text has left: record it even when the process is told to stop.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	handler := q.handler(m.Kind)
	record := func(settled func(context.Context, Stored, Outcome) error) error {
		return q.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
			tag, err := db.Querier(ctx, q.pool).Exec(ctx, `UPDATE `+Table+`
				SET status = $3, error = $4, provider_message_id = NULLIF($5, ''),
					sent_at = CASE WHEN $3 = 'sent' THEN $6::timestamptz END,
					body = CASE WHEN $7 THEN '' ELSE body END, updated_at = now()
				WHERE id = $1 AND status = 'sending' AND claimed_at = $2`,
				m.ID, m.claimedAt, outcome.Status, outcome.Reason, messageID, outcome.At, handler.Forget)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return errClaimLost
			}
			if settled == nil {
				return nil
			}
			return settled(ctx, m.Stored, outcome)
		})
	}
	err := record(handler.Settled)
	if err == nil || errors.Is(err, errClaimLost) {
		return
	}
	logging.LogInfraFailure(ctx, "textqueue.settle_failed", "textqueue.Queue.settle", "settled_hook", err)
	// The record's own state could not be written. The text must still not be
	// sent again, so its outcome is kept without it.
	if err := record(nil); err != nil && !errors.Is(err, errClaimLost) {
		logging.LogInfraFailure(ctx, "textqueue.settle_failed", "textqueue.Queue.settle", "record_outcome", err)
	}
}

// PurgeSettled deletes texts that settled more than keep ago. The retention
// job runs it across tenants.
func PurgeSettled(ctx context.Context, pool db.Pool, now time.Time, keep time.Duration) error {
	_, err := pool.Exec(ctx, `DELETE FROM `+Table+`
		WHERE status IN ('sent', 'failed', 'cancelled') AND updated_at < $1`, now.Add(-keep))
	if err != nil {
		return fmt.Errorf("textqueue: purge settled texts: %w", err)
	}
	return nil
}
