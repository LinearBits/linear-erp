package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Request statuses in journal_post_requests.
const (
	journalRequestPending   = "pending"
	journalRequestPosted    = "posted"
	journalRequestCancelled = "cancelled"
)

// journalRequestRetryMaxAttempts stops the background job retrying a request
// the ledger keeps refusing (50 five-minute runs, about four hours); it stays
// listed, and a person's retry (RetryPending) still posts it once fixed.
const journalRequestRetryMaxAttempts = 50

// journalRequestRetryScopes caps the companies one background run retries.
const journalRequestRetryScopes = 500

// EventJournalRequestPosted reports that a journal another suite could not
// get posted at once has posted: one deferred on the outbox, or kept pending
// (refused, or waiting for finance to be on) and posted by a retry. Its
// payload is dedupe_key, source_type, source_id and journal_id, on the
// request's tenant and company, so the source can link its journal. It is
// enqueued in the posting's transaction, once per dedupe key; a request
// posted while its caller waits is not reported (the caller has the id).
const EventJournalRequestPosted = journalpost.EventRequestPosted

// journalRequests is finance's journal request ledger
// (plugincaps.CapJournalRequests). Post and reverse requests for one dedupe
// key are serialized by a transaction advisory lock, so a cancel that arrives
// before its post (or a post that arrives after its cancel) ends the same way
// whatever the order.
type journalRequests struct {
	post    plugincaps.FinancePostPort
	crud    plugincaps.CRUDPort
	pool    db.Pool
	txMgr   db.TxManager
	enabled func(ctx context.Context, tenantID, companyID string) bool
	// outbox carries EventJournalRequestPosted; the finance module sets it.
	// Without one, nothing is reported.
	outbox events.OutboxWriter
}

// NewJournalRequestsPort builds the journal request ledger over finance's post
// port. enabled reports whether finance is on for a tenant: while it is off,
// requests are kept and posted once it is on.
func NewJournalRequestsPort(post plugincaps.FinancePostPort, crudPort plugincaps.CRUDPort, pool db.Pool, txMgr db.TxManager, enabled func(ctx context.Context, tenantID, companyID string) bool) plugincaps.JournalRequestsPort {
	return &journalRequests{post: post, crud: crudPort, pool: pool, txMgr: txMgr, enabled: enabled}
}

var _ plugincaps.JournalRequestsPort = (*journalRequests)(nil)

type requestRow struct {
	status    string
	journalID string
	attempts  int
	found     bool
}

func (j *journalRequests) q(ctx context.Context) db.DBTX {
	if tx := db.TxFromContext(ctx); tx != nil {
		return tx
	}
	return j.pool
}

// inTx runs fn in the caller's transaction, or a new tenant-scoped one.
func (j *journalRequests) inTx(ctx context.Context, fn func(context.Context) error) error {
	if db.TxFromContext(ctx) != nil || j.txMgr == nil {
		return fn(ctx)
	}
	return j.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error { return fn(txCtx) })
}

func (j *journalRequests) lock(ctx context.Context, tenantID, companyID, key string) error {
	_, err := j.q(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"journal_request:"+tenantID+":"+companyID+":"+key)
	return err
}

func (j *journalRequests) row(ctx context.Context, tenantID, companyID, key string) (requestRow, error) {
	var r requestRow
	var journalID *string
	err := j.q(ctx).QueryRow(ctx, `SELECT status, journal_id, attempts FROM journal_post_requests
		WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = $3`, tenantID, companyID, key).Scan(&r.status, &journalID, &r.attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return r, fmt.Errorf("read journal request %s: %w", key, err)
	}
	r.found = true
	if journalID != nil {
		r.journalID = *journalID
	}
	return r, nil
}

func (j *journalRequests) save(ctx context.Context, tenantID, companyID string, req plugincaps.JournalRequest, status, journalID, lastError string, countAttempt bool) error {
	var body []byte
	if status != journalRequestCancelled || req.Entry.DedupeKey != "" && len(req.Entry.Lines) > 0 {
		raw, err := json.Marshal(req.Entry)
		if err != nil {
			return err
		}
		body = raw
	}
	attempt := 0
	if countAttempt {
		attempt = 1
	}
	_, err := j.q(ctx).Exec(ctx, `
INSERT INTO journal_post_requests (tenant_id, company_id, dedupe_key, source_type, source_id, source_number, status, request, attempts, last_error, journal_id)
VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9, NULLIF($10, ''), NULLIF($11, ''))
ON CONFLICT (tenant_id, company_id, dedupe_key) DO UPDATE SET
    status = EXCLUDED.status,
    request = COALESCE(EXCLUDED.request, journal_post_requests.request),
    attempts = journal_post_requests.attempts + $9,
    last_error = EXCLUDED.last_error,
    journal_id = COALESCE(EXCLUDED.journal_id, journal_post_requests.journal_id),
    updated_at = now()`,
		tenantID, companyID, req.Entry.DedupeKey, req.SourceType, req.SourceID, req.SourceNumber,
		status, body, attempt, lastError, journalID)
	if err != nil {
		return fmt.Errorf("save journal request %s: %w", req.Entry.DedupeKey, err)
	}
	return nil
}

func requestScope(ctx context.Context, companyID string) (string, string, error) {
	scope := tenant.FromContext(ctx)
	if companyID = strings.TrimSpace(companyID); companyID == "" {
		companyID = scope.CompanyID
	}
	if scope.TenantID == "" || companyID == "" {
		return "", "", apperr.Validation("a journal request needs a tenant and a company")
	}
	return scope.TenantID, companyID, nil
}

// tryPost posts in a savepoint so a refusal leaves the caller's transaction usable.
func (j *journalRequests) tryPost(ctx context.Context, entry plugincaps.JournalEntryRequest) (string, error) {
	tx := db.TxFromContext(ctx)
	if tx != nil {
		if _, err := tx.Exec(ctx, "SAVEPOINT journal_request_post"); err != nil {
			return "", err
		}
	}
	res, err := j.post.PostJournalEntry(ctx, entry)
	if err == nil && !res.Posted {
		msg := strings.Join(res.ValidationErrors, "; ")
		if msg == "" {
			msg = "journal was not posted"
		}
		err = ledgerRefusal(msg)
	}
	if tx != nil {
		if err != nil {
			if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT journal_request_post"); rbErr != nil {
				return "", errors.Join(err, rbErr)
			}
		} else if _, relErr := tx.Exec(ctx, "RELEASE SAVEPOINT journal_request_post"); relErr != nil {
			return "", relErr
		}
	}
	if err != nil {
		return "", err
	}
	return res.EntryID, nil
}

// ledgerRefusal is a posting the ledger answered with validation errors.
type ledgerRefusal string

func (r ledgerRefusal) Error() string { return string(r) }

// refusalText is what the ledger said, without internal detail.
func refusalText(err error) string {
	var refusal ledgerRefusal
	if errors.As(err, &refusal) {
		return string(refusal)
	}
	return apperr.ClientMessage(err)
}

// ledgerRefused tells a posting the ledger refused (closed period, missing
// account, unbalanced lines) from one that could not run.
func ledgerRefused(err error) bool {
	var refusal ledgerRefusal
	if errors.As(err, &refusal) {
		return true
	}
	status := apperr.HTTPStatus(err)
	return status >= 400 && status < 500
}

func (j *journalRequests) PostOrQueue(ctx context.Context, req plugincaps.JournalRequest) (plugincaps.JournalRequestOutcome, error) {
	return j.postOrQueue(ctx, req, false)
}

// postOrQueue posts req or keeps it pending. deferred: the request did not
// come from a caller waiting for the outcome (an outbox delivery or a retry
// of a kept row), so a posting is reported with EventJournalRequestPosted.
func (j *journalRequests) postOrQueue(ctx context.Context, req plugincaps.JournalRequest, deferred bool) (plugincaps.JournalRequestOutcome, error) {
	var out plugincaps.JournalRequestOutcome
	tenantID, companyID, err := requestScope(ctx, req.Entry.CompanyID)
	if err != nil {
		return out, err
	}
	req.Entry.CompanyID = companyID
	if req.Entry.Date.IsZero() {
		// A kept request posts later; date it now (finance books the company's
		// calendar day of this instant), not on the day it finally posts.
		req.Entry.Date = time.Now().UTC()
	}
	key := strings.TrimSpace(req.Entry.DedupeKey)
	if key == "" {
		return out, apperr.Validation("a journal request needs a dedupe key")
	}
	err = j.inTx(ctx, func(txCtx context.Context) error {
		if err := j.lock(txCtx, tenantID, companyID, key); err != nil {
			return err
		}
		existing, err := j.row(txCtx, tenantID, companyID, key)
		if err != nil {
			return err
		}
		switch existing.status {
		case journalRequestCancelled:
			out = plugincaps.JournalRequestOutcome{Cancelled: true}
			return nil
		case journalRequestPosted:
			out = plugincaps.JournalRequestOutcome{Posted: true, JournalID: existing.journalID}
			return nil
		}
		if j.enabled != nil && !j.enabled(txCtx, tenantID, companyID) {
			out = plugincaps.JournalRequestOutcome{Pending: true, LastError: "finance is off for this workspace"}
			return j.save(txCtx, tenantID, companyID, req, journalRequestPending, "", out.LastError, false)
		}
		journalID, postErr := j.tryPost(txCtx, req.Entry)
		if postErr != nil && req.Strict && ledgerRefused(postErr) {
			return apperr.Validation("the ledger refused its journal: " + refusalText(postErr))
		}
		if postErr != nil {
			logging.InfraEvent(txCtx, slog.LevelWarn, "finance.journal_request.deferred",
				logging.ErrorAttr(postErr), slog.String("source_type", req.SourceType), slog.String("source_id", req.SourceID))
			out = plugincaps.JournalRequestOutcome{Pending: true, LastError: postErr.Error()}
			return j.save(txCtx, tenantID, companyID, req, journalRequestPending, "", postErr.Error(), true)
		}
		out = plugincaps.JournalRequestOutcome{Posted: true, JournalID: journalID}
		if deferred {
			if err := j.reportPosted(txCtx, tenantID, companyID, req, journalID); err != nil {
				return err
			}
		}
		if existing.found {
			return j.save(txCtx, tenantID, companyID, req, journalRequestPosted, journalID, "", true)
		}
		return j.markPosted(txCtx, tenantID, companyID, req, journalID)
	})
	return out, err
}

// markPosted records a request posted at once. The row is what serializes a
// post and a reverse of the same key: the advisory lock orders them, but
// under REPEATABLE READ the one that waited still reads its older snapshot,
// so it must write the same row to find the other's commit (a serialization
// failure its transaction retries on a fresh snapshot). The request body is
// not kept: the journal is the record.
func (j *journalRequests) markPosted(ctx context.Context, tenantID, companyID string, req plugincaps.JournalRequest, journalID string) error {
	_, err := j.q(ctx).Exec(ctx, `
INSERT INTO journal_post_requests (tenant_id, company_id, dedupe_key, source_type, source_id, source_number, status, attempts, journal_id)
VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), 'posted', 1, NULLIF($7, ''))
ON CONFLICT (tenant_id, company_id, dedupe_key) DO UPDATE SET
    status = 'posted',
    journal_id = COALESCE(EXCLUDED.journal_id, journal_post_requests.journal_id),
    last_error = NULL,
    updated_at = now()`,
		tenantID, companyID, req.Entry.DedupeKey, req.SourceType, req.SourceID, req.SourceNumber, journalID)
	if err != nil {
		return fmt.Errorf("record journal request %s posted: %w", req.Entry.DedupeKey, err)
	}
	return nil
}

// reportPosted enqueues EventJournalRequestPosted in the posting's
// transaction.
func (j *journalRequests) reportPosted(ctx context.Context, tenantID, companyID string, req plugincaps.JournalRequest, journalID string) error {
	if j.outbox == nil || strings.TrimSpace(journalID) == "" {
		return nil
	}
	key := strings.TrimSpace(req.Entry.DedupeKey)
	err := j.outbox.Enqueue(ctx, events.Event{
		Type:      EventJournalRequestPosted,
		Version:   1,
		TenantID:  tenantID,
		CompanyID: companyID,
		EntityID:  req.SourceID,
		Payload: map[string]any{
			"dedupe_key":  key,
			"source_type": req.SourceType,
			"source_id":   req.SourceID,
			"journal_id":  journalID,
		},
		// One report per request: keys are unique per company.
		DedupKey: string(EventJournalRequestPosted) + ":" + companyID + ":" + key,
	})
	if err != nil {
		return fmt.Errorf("report journal request %s posted: %w", key, err)
	}
	return nil
}

func (j *journalRequests) ReverseOrCancel(ctx context.Context, rev plugincaps.JournalReversal) (plugincaps.JournalRequestOutcome, error) {
	return j.reverseOrCancel(ctx, rev, false)
}

// reverseOrCancel is ReverseOrCancel; deferred is postOrQueue's, for the
// reversal journal.
func (j *journalRequests) reverseOrCancel(ctx context.Context, rev plugincaps.JournalReversal, deferred bool) (plugincaps.JournalRequestOutcome, error) {
	var out plugincaps.JournalRequestOutcome
	tenantID, companyID, err := requestScope(ctx, rev.CompanyID)
	if err != nil {
		return out, err
	}
	key := strings.TrimSpace(rev.DedupeKey)
	if key == "" || strings.TrimSpace(rev.ReversalKey) == "" {
		return out, apperr.Validation("a reversal needs the original and the reversal keys")
	}
	original := plugincaps.JournalRequest{SourceType: rev.SourceType, SourceID: rev.SourceID, SourceNumber: rev.SourceNumber,
		Entry: plugincaps.JournalEntryRequest{CompanyID: companyID, DedupeKey: key}}
	err = j.inTx(ctx, func(txCtx context.Context) error {
		if err := j.lock(txCtx, tenantID, companyID, key); err != nil {
			return err
		}
		existing, err := j.row(txCtx, tenantID, companyID, key)
		if err != nil {
			return err
		}
		journalID := ""
		switch existing.status {
		case journalRequestCancelled:
			out = plugincaps.JournalRequestOutcome{Cancelled: true}
			return nil
		case journalRequestPending:
			out = plugincaps.JournalRequestOutcome{Cancelled: true}
			return j.save(txCtx, tenantID, companyID, original, journalRequestCancelled, "", "reversed before it posted", false)
		case journalRequestPosted:
			journalID = existing.journalID
		default:
			// No request: posted directly, or never. The ledger answers.
			journalID, err = j.postedJournalID(txCtx, tenantID, companyID, key)
			if err != nil {
				return err
			}
			if journalID == "" {
				out = plugincaps.JournalRequestOutcome{Cancelled: true}
				return j.save(txCtx, tenantID, companyID, original, journalRequestCancelled, "", "reversed before it was requested", false)
			}
		}
		lines, err := j.reversalLines(txCtx, tenantID, companyID, journalID, rev.LinePrefix)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			out = plugincaps.JournalRequestOutcome{Cancelled: true}
			return nil
		}
		date := rev.Date
		if date.IsZero() {
			date = time.Now()
		}
		out, err = j.postOrQueue(txCtx, plugincaps.JournalRequest{
			SourceType: rev.SourceType, SourceID: rev.SourceID, SourceNumber: rev.SourceNumber,
			Entry: plugincaps.JournalEntryRequest{
				CompanyID: companyID, Date: date, Description: rev.Description, Lines: lines,
				DedupeKey: rev.ReversalKey, ReferenceType: firstNonBlank(rev.ReferenceType, rev.SourceType), ReferenceID: rev.SourceID,
				ReferenceNumber: rev.SourceNumber, JournalType: "reversal",
			},
		}, deferred)
		return err
	})
	return out, err
}

// postedJournalID finds the live journal posted under key.
func (j *journalRequests) postedJournalID(ctx context.Context, tenantID, companyID, key string) (string, error) {
	rows, _, err := j.crud.List(ctx, "JournalEntry", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "dedupe_key": key, "__skip_total": true,
	}, 5, 0)
	if err != nil {
		return "", fmt.Errorf("look up journal %s: %w", key, err)
	}
	for _, r := range rows {
		switch strings.ToLower(crud.Stringify(r["status"])) {
		case "voided", "void", "cancelled", "draft":
			continue
		}
		return crud.Stringify(r["id"]), nil
	}
	return "", nil
}

// reversalLines mirrors a posted journal's ledger lines.
func (j *journalRequests) reversalLines(ctx context.Context, tenantID, companyID, journalID, prefix string) ([]plugincaps.JournalLine, error) {
	var out []plugincaps.JournalLine
	const page = 500
	for offset := int32(0); ; offset += page {
		rows, _, err := j.crud.List(ctx, "TransactionLedger", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "journal_id": journalID, "__skip_total": true,
		}, page, offset)
		if err != nil {
			return nil, fmt.Errorf("read journal %s lines: %w", journalID, err)
		}
		for _, l := range rows {
			if strings.EqualFold(crud.Stringify(l["status"]), "voided") {
				continue
			}
			debit, credit := conv.ToFloat64(l["debit"]), conv.ToFloat64(l["credit"])
			if debit == 0 && credit == 0 {
				continue
			}
			desc := crud.Stringify(conv.FirstNonNil(l["description"], l["notes"]))
			out = append(out, plugincaps.JournalLine{
				AccountID: crud.Stringify(l["account_id"]), Debit: credit, Credit: debit, Description: prefix + desc,
				CostSource: plugincaps.CostSource{CostCenterID: crud.Stringify(l["cost_center_id"])},
			})
		}
		if len(rows) < page {
			return out, nil
		}
	}
}

func (j *journalRequests) ListRequests(ctx context.Context, sourceTypes []string, status string, limit, offset int) ([]plugincaps.JournalRequestRecord, int64, error) {
	tenantID, companyID, err := requestScope(ctx, "")
	if err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	sourceTypes = nonNilTypes(sourceTypes)
	var out []plugincaps.JournalRequestRecord
	var total int64
	err = j.inTx(ctx, func(txCtx context.Context) error {
		where := `tenant_id = $1 AND company_id = $2 AND ($3 = '' OR status = $3) AND (cardinality($4::text[]) = 0 OR source_type = ANY ($4))`
		args := []any{tenantID, companyID, strings.TrimSpace(status), sourceTypes}
		if err := j.q(txCtx).QueryRow(txCtx, `SELECT count(*) FROM journal_post_requests WHERE `+where, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := j.q(txCtx).Query(txCtx, `SELECT id::text, dedupe_key, source_type, source_id, COALESCE(source_number, ''), status,
			attempts, COALESCE(last_error, ''), COALESCE(journal_id, ''), created_at, updated_at
			FROM journal_post_requests WHERE `+where+` ORDER BY created_at DESC, id LIMIT $5 OFFSET $6`, append(args, limit, offset)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r plugincaps.JournalRequestRecord
			if err := rows.Scan(&r.ID, &r.DedupeKey, &r.SourceType, &r.SourceID, &r.SourceNumber, &r.Status,
				&r.Attempts, &r.LastError, &r.JournalID, &r.CreatedAt, &r.UpdatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list journal requests: %w", err)
	}
	return out, total, nil
}
