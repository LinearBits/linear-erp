package mailqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	pollInterval = 15 * time.Second
	batchSize    = 20
	parallel     = 4
	// claimLease is longer than any send takes: a row still in sending after it
	// belongs to a worker that died, and is sent again under the same
	// idempotency key.
	claimLease = 5 * time.Minute
)

// retryDelays are the waits after each failed attempt; after the last one the
// mail has failed.
var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour}

// Reasons a mail failed, as the person who sent it reads them.
const (
	reasonRefused     = "The mail server refused this address or message."
	reasonUnreachable = "The email service could not be reached."
	reasonExpired     = "It could not be sent in time."
	reasonNoServer    = "The company no longer has a mail server of its own."
)

// Run sends due mails until ctx ends: at once when this process queued one,
// and on a timer for reminders, retries and mails queued by other replicas.
func (q *Queue) Run(ctx context.Context) {
	timer := time.NewTicker(pollInterval)
	defer timer.Stop()
	for {
		if _, err := q.DeliverDue(ctx); err != nil && ctx.Err() == nil {
			logging.LogInfraFailure(ctx, "mailqueue.deliver_failed", "mailqueue.Queue.Run", "deliver_due", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-q.wake:
		}
	}
}

// DeliverDue sends every mail that is due now and returns how many it settled.
// Nothing is claimed while email is not configured: the mails wait, and expire.
func (q *Queue) DeliverDue(ctx context.Context) (int, error) {
	if !q.Available() {
		return 0, nil
	}
	settled := 0
	for ctx.Err() == nil {
		mails, err := q.claim(ctx)
		if err != nil {
			return settled, err
		}
		if len(mails) == 0 {
			return settled, nil
		}
		var (
			wg    sync.WaitGroup
			slots = make(chan struct{}, parallel)
		)
		for _, m := range mails {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				q.deliver(ctx, m)
			})
		}
		wg.Wait()
		settled += len(mails)
	}
	return settled, ctx.Err()
}

// claim marks a batch of due mails as being sent. The rows belong to every
// tenant, so it reads past row-level security; each one is then handled in the
// scope of its own tenant and company. The mails of a workspace or company that
// is closed wait until it is open again, and expire.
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
				m.recipient, m.attempts, m.from_name, m.reply_to, m.subject, m.html_body, m.text_body, m.attachments, m.expires_at, m.round, m.unsubscribe_url`,
			now, now.Add(-claimLease), batchSize)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var (
				m      claimed
				round  int
				packed []byte
				files  []storedAttachment
			)
			if err := rows.Scan(&m.ID, &m.TenantID, &m.CompanyID, &m.DedupeKey, &m.Kind, &m.EntityType, &m.EntityID,
				&m.To, &m.Attempts, &m.message.FromName, &m.message.ReplyTo, &m.message.Subject, &m.message.HTML, &m.message.Text,
				&packed, &m.expiresAt, &round, &m.message.UnsubscribeURL); err != nil {
				return err
			}
			if err := json.Unmarshal(packed, &files); err != nil {
				return fmt.Errorf("attachments of %s: %w", m.ID, err)
			}
			for _, f := range files {
				m.message.Attachments = append(m.message.Attachments, email.Attachment(f))
			}
			m.message.To = []string{m.To}
			m.message.IdempotencyKey = fmt.Sprintf("erp-mail:%s:%d", m.ID, round)
			m.claimedAt = now
			out = append(out, m)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("mailqueue: claim mails: %w", err)
	}
	return out, nil
}

type claimed struct {
	Stored
	message   email.Message
	expiresAt time.Time
	claimedAt time.Time
}

func (q *Queue) deliver(ctx context.Context, m claimed) {
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: m.TenantID, CompanyID: m.CompanyID, UserID: "system", Role: "system"})
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(ctx, "mailqueue.deliver", p)
		}
	}()
	log := []any{slog.String("mail_id", m.ID), slog.String("kind", m.Kind), slog.Int("attempt", m.Attempts)}
	if q.now().After(m.expiresAt) {
		q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: reasonExpired}, "")
		return
	}
	handler := q.handler(m.Kind)
	if handler.StillWanted != nil {
		wanted, err := handler.StillWanted(ctx, m.Stored)
		if err != nil {
			logging.L(ctx).Warn("mailqueue.still_wanted_failed", append(log, logging.ErrorAttr(err))...)
			q.retryLater(ctx, m, reasonUnreachable)
			return
		}
		if !wanted {
			q.settle(ctx, m, Outcome{Status: StatusCancelled}, "")
			return
		}
	}
	messageID, err := q.mailer.SendMessage(ctx, m.message)
	var refusal *email.Refusal
	switch {
	case err == nil:
		logging.L(ctx).Info("mailqueue.sent", log...)
		q.settle(ctx, m, Outcome{Status: StatusSent}, messageID)
	case ctx.Err() != nil:
		// Shutting down: the lease runs out and the next worker sends it under
		// the same idempotency key.
	case errors.As(err, &refusal):
		logging.L(ctx).Warn("mailqueue.not_allowed", append(log, logging.ErrorAttr(err))...)
		q.postpone(ctx, m, *refusal)
	case email.IsPermanent(err):
		logging.L(ctx).Warn("mailqueue.refused", append(log, logging.ErrorAttr(err))...)
		q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: reasonRefused}, "")
	case errors.Is(err, email.ErrNoOwnServer):
		q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: reasonNoServer}, "")
	default:
		logging.L(ctx).Warn("mailqueue.attempt_failed", append(log, logging.ErrorAttr(err))...)
		q.retryLater(ctx, m, reasonUnreachable)
	}
}

// retryLater queues the mail for its next attempt, or fails it after the last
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
		logging.LogInfraFailure(ctx, "mailqueue.requeue_failed", "mailqueue.Queue.retryLater", "update", err)
	}
}

// postpone queues the mail for when it is allowed to leave, which costs it no
// attempt, or fails it when that is never or too late.
func (q *Queue) postpone(ctx context.Context, m claimed, refusal email.Refusal) {
	if refusal.Again.IsZero() {
		q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: refusal.Reason}, "")
		return
	}
	// Never due at once again: the worker would claim it in a loop.
	again := refusal.Again
	if least := q.now().Add(time.Minute); again.Before(least) {
		again = least
	}
	if again.After(m.expiresAt) {
		q.settle(ctx, m, Outcome{Status: StatusFailed, Reason: refusal.Reason}, "")
		return
	}
	if _, err := q.pool.Exec(ctx, `UPDATE `+Table+`
		SET status = 'queued', send_at = $3, error = $4, attempts = attempts - 1, claimed_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'sending' AND claimed_at = $2`,
		m.ID, m.claimedAt, again, refusal.Reason); err != nil {
		logging.LogInfraFailure(ctx, "mailqueue.requeue_failed", "mailqueue.Queue.postpone", "update", err)
	}
}

// errClaimLost stops settle when another worker took the mail over.
var errClaimLost = errors.New("mailqueue: the claim ran out")

func (q *Queue) settle(ctx context.Context, m claimed, outcome Outcome, messageID string) {
	outcome.At = q.now()
	// The mail has left: record it even when the process is told to stop.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	handler := q.handler(m.Kind)
	record := func(settled func(context.Context, Stored, Outcome) error) error {
		return q.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
			tag, err := db.Querier(ctx, q.pool).Exec(ctx, `UPDATE `+Table+`
				SET status = $3, error = $4, provider_message_id = NULLIF($5, ''),
					sent_at = CASE WHEN $3 = 'sent' THEN $6::timestamptz END,
					attachments = CASE WHEN $3 = 'failed' THEN attachments ELSE '[]'::jsonb END,
					html_body = CASE WHEN $7 THEN '' ELSE html_body END, text_body = CASE WHEN $7 THEN '' ELSE text_body END,
					updated_at = now()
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
	logging.LogInfraFailure(ctx, "mailqueue.settle_failed", "mailqueue.Queue.settle", "settled_hook", err)
	// The record's own state could not be written. The mail must still not be
	// sent again, so its outcome is kept without it.
	if err := record(nil); err != nil && !errors.Is(err, errClaimLost) {
		logging.LogInfraFailure(ctx, "mailqueue.settle_failed", "mailqueue.Queue.settle", "record_outcome", err)
	}
}

// PurgeSettled deletes mails that settled more than keep ago. The retention job
// runs it across tenants.
func PurgeSettled(ctx context.Context, pool db.Pool, now time.Time, keep time.Duration) error {
	_, err := pool.Exec(ctx, `DELETE FROM `+Table+`
		WHERE status IN ('sent', 'failed', 'cancelled') AND updated_at < $1`, now.Add(-keep))
	if err != nil {
		return fmt.Errorf("mailqueue: purge settled mails: %w", err)
	}
	return nil
}
