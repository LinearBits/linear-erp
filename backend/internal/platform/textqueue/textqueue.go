// Package textqueue sends the ERP's text messages to people outside the
// workspace: booking confirmations and reminders, updates on an online order.
//
// It is the mail queue's sibling and works the same way: a module calls
// Enqueue inside the transaction of the change the text is about, the text is
// stored with that change (outbound_texts) and one worker sends it afterwards
// through the company's own Twilio account. DedupeKey names the event, so
// handling the same event twice queues one text. A text is its own table and
// worker, not a kind of mail, so nothing about mail changes: mail keeps its
// idempotency keys, attachments, shared-address rules and retry times.
//
// A number that cannot be written the way the world dials it is never handed
// to Twilio: the text is kept as failed with the reason, where staff see it.
package textqueue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/phone"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Table is the queue's table.
const Table = "outbound_texts"

// DefaultLifetime is how long after SendAt a text is still worth sending.
const DefaultLifetime = 12 * time.Hour

// maxBody is ten messages long; nothing the ERP writes comes near it.
const maxBody = 1600

// Statuses of a queued text.
const (
	StatusQueued    = "queued"
	StatusSending   = "sending"
	StatusSent      = "sent"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// MaxToOneNumberADay is how many texts one phone gets from a company in 24
// hours. A stranger can type any number on a booking page: this keeps the
// company's texts from being turned on somebody.
const MaxToOneNumberADay = 10

// Reasons a text was never handed to Twilio.
const (
	ReasonBadNumber = "This phone number is not complete. Write it with its country code, such as +15550103000."
	ReasonTooMany   = "This number already got 10 texts from you in a day, so this one was not sent."
)

// Text is one text message to one phone.
type Text struct {
	// DedupeKey names the event in this company: "appointment:<id>:reminder:…".
	DedupeKey string
	// Kind picks the Handler that is asked before the text leaves and told how
	// it went.
	Kind       string
	EntityType string
	EntityID   string

	// To is the phone as the person gave it. A number without a country code is
	// read as one of the company's country.
	To   string
	Body string

	// SendAt is when the text may leave; zero is now.
	SendAt time.Time
	// ExpiresAt is when the text is too late to send; zero is DefaultLifetime
	// after SendAt.
	ExpiresAt time.Time
}

// Stored is a text as the queue holds it.
type Stored struct {
	ID         string
	TenantID   string
	CompanyID  string
	DedupeKey  string
	Kind       string
	EntityType string
	EntityID   string
	// To is the phone in E.164.
	To       string
	Attempts int
}

// Outcome is how a text ended.
type Outcome struct {
	// Status is StatusSent, StatusFailed or StatusCancelled.
	Status string
	// Reason says in plain words why a text failed; empty when sent.
	Reason string
	At     time.Time
}

// Handler is what a module does around its own kind of text. Both hooks run in
// the scope of the text's tenant and company.
type Handler struct {
	// StillWanted is asked just before the text leaves; false cancels it. Nil
	// always sends.
	StillWanted func(ctx context.Context, m Stored) (bool, error)
	// Settled runs in the transaction that records the outcome.
	Settled func(ctx context.Context, m Stored, outcome Outcome) error
	// Forget removes the words of a text once it is settled: it holds a link
	// that opens a booking or an order for whoever has it.
	Forget bool
}

// Sender is the company's own text account; *companytext.Service is one.
type Sender interface {
	On(ctx context.Context) (bool, error)
	StopHint(ctx context.Context) (string, error)
	Own(ctx context.Context) (*companytext.Sending, error)
	Send(ctx context.Context, account sms.Account, to, body string) (string, error)
	Stopped(ctx context.Context, phone string) (bool, error)
	Stop(ctx context.Context, phone, source string) error
	Take(ctx context.Context, perDay int) error
	GiveBack(ctx context.Context)
}

// Queue stores texts and sends them.
type Queue struct {
	pool   db.Pool
	tx     db.TxManager
	sender Sender
	now    func() time.Time
	wake   chan struct{}

	mu       sync.RWMutex
	handlers map[string]Handler
}

// New returns a queue over pool that sends through sender.
func New(pool db.Pool, tx db.TxManager, sender Sender, now func() time.Time) *Queue {
	if now == nil {
		now = time.Now
	}
	return &Queue{
		pool: pool, tx: tx, sender: sender, now: now,
		wake: make(chan struct{}, 1), handlers: map[string]Handler{},
	}
}

// Available reports whether the company in ctx can text: it has an account of
// its own. A caller asks before it writes a text.
func (q *Queue) Available(ctx context.Context) (bool, error) {
	if q == nil || q.pool == nil || q.sender == nil {
		return false, nil
	}
	return q.sender.On(ctx)
}

// StopHint is the words that tell the reader how to stop the company's texts,
// to end a text with while it stays one message. It is empty when the company
// sends under a name, which takes no answers.
func (q *Queue) StopHint(ctx context.Context) (string, error) {
	if q == nil || q.sender == nil {
		return "", nil
	}
	return q.sender.StopHint(ctx)
}

// Handle registers the hooks of a kind of text.
func (q *Queue) Handle(kind string, h Handler) {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.handlers[kind] = h
}

func (q *Queue) handler(kind string) Handler {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.handlers[kind]
}

// Number is phone as the company in ctx would dial it from anywhere, in
// E.164, and whether it could be written so.
func (q *Queue) Number(ctx context.Context, raw string) (string, bool, error) {
	if q == nil || q.pool == nil || strings.TrimSpace(raw) == "" {
		return "", false, nil
	}
	scope := tenant.FromContext(ctx)
	var country *string
	err := db.Querier(ctx, q.pool).QueryRow(ctx, `SELECT country FROM companies WHERE tenant_id = $1 AND id = $2`,
		scope.TenantID, scope.CompanyID).Scan(&country)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("textqueue: read the company's country: %w", err)
	}
	region := ""
	if country != nil {
		region = companytext.Region(*country)
	}
	number, ok := phone.E164(raw, region)
	return number, ok, nil
}

// Enqueue stores t for the scope's company, in the caller's transaction when
// there is one, and reports whether it will be sent: a text with the same
// DedupeKey is not stored twice, whatever became of the first, and one to a
// number that cannot be dialed is stored as failed.
func (q *Queue) Enqueue(ctx context.Context, t Text) (bool, error) {
	return q.insert(ctx, t, `ON CONFLICT (tenant_id, company_id, dedupe_key) DO NOTHING`)
}

// Schedule stores t like Enqueue, and replaces an earlier text of the same
// DedupeKey that has not been sent: a reminder moves with its booking. A text
// that was sent, or is being sent, stays as it is.
func (q *Queue) Schedule(ctx context.Context, t Text) (bool, error) {
	return q.insert(ctx, t, `ON CONFLICT (tenant_id, company_id, dedupe_key) DO UPDATE SET
			kind = EXCLUDED.kind, entity_type = EXCLUDED.entity_type, entity_id = EXCLUDED.entity_id,
			recipient = EXCLUDED.recipient, body = EXCLUDED.body, status = EXCLUDED.status, attempts = 0,
			round = `+Table+`.round + 1, error = EXCLUDED.error, claimed_at = NULL,
			send_at = EXCLUDED.send_at, expires_at = EXCLUDED.expires_at, updated_at = now()
		WHERE `+Table+`.status IN ('queued', 'failed', 'cancelled')`)
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func (q *Queue) insert(ctx context.Context, t Text, onConflict string) (bool, error) {
	if q == nil || q.pool == nil {
		return false, errors.New("textqueue: the text queue is not configured")
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return false, errors.New("textqueue: a text needs a tenant and a company")
	}
	body := oneLine(t.Body)
	switch {
	case strings.TrimSpace(t.To) == "":
		return false, errors.New("textqueue: the text has no recipient")
	case t.DedupeKey == "" || t.Kind == "":
		return false, errors.New("textqueue: the text needs a dedupe key and a kind")
	case body == "" || len([]rune(body)) > maxBody:
		return false, errors.New("textqueue: the text needs a body of at most ten messages")
	}
	to, ok, err := q.Number(ctx, t.To)
	if err != nil {
		return false, err
	}
	status, reason := StatusQueued, ""
	if !ok {
		// Kept as it was typed, so staff see which number to correct.
		to, status, reason = oneLine(t.To), StatusFailed, ReasonBadNumber
		if runes := []rune(to); len(runes) > 40 {
			to = string(runes[:40])
		}
	}
	sendAt := t.SendAt
	if sendAt.IsZero() {
		sendAt = q.now()
	}
	expiresAt := t.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = sendAt.Add(DefaultLifetime)
	}
	// Run the per-recipient 24h cap check and insert inside a transaction
	// serialized by a per-(tenant, company, recipient) advisory lock so
	// concurrent requests cannot bypass MaxToOneNumberADay.
	var queued bool
	store := func(txCtx context.Context) error {
		qer := db.Querier(txCtx, q.pool)
		if ok {
			lockKey := "textqueue:" + scope.TenantID + ":" + scope.CompanyID + ":" + to
			if _, err := qer.Exec(txCtx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
				return fmt.Errorf("textqueue: lock recipient: %w", err)
			}
			var lately int
			if err := qer.QueryRow(txCtx, `SELECT count(*) FROM `+Table+`
				WHERE tenant_id = $1 AND company_id = $2 AND recipient = $3 AND created_at > $4 AND status <> 'failed' AND dedupe_key <> $5`,
				scope.TenantID, scope.CompanyID, to, q.now().Add(-24*time.Hour), t.DedupeKey).Scan(&lately); err != nil {
				return fmt.Errorf("textqueue: count the texts to a number: %w", err)
			}
			if lately >= MaxToOneNumberADay {
				ok, status, reason = false, StatusFailed, ReasonTooMany
			}
		}
		tag, err := qer.Exec(txCtx, `INSERT INTO `+Table+` (
				tenant_id, company_id, dedupe_key, kind, entity_type, entity_id, recipient, body, status, error,
				send_at, expires_at, created_by_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NULLIF($13, ''))
			`+onConflict,
			scope.TenantID, scope.CompanyID, t.DedupeKey, t.Kind, t.EntityType, t.EntityID, to, body, status, reason,
			sendAt, expiresAt, scope.UserID)
		if err != nil {
			return fmt.Errorf("textqueue: store text: %w", err)
		}
		queued = tag.RowsAffected() > 0 && ok
		return nil
	}
	if db.TxFromContext(ctx) != nil || q.tx == nil {
		err = store(ctx)
	} else {
		err = db.WithReadCommittedTx(ctx, q.tx, func(txCtx context.Context, _ db.Tx) error { return store(txCtx) })
	}
	if err != nil {
		return false, err
	}
	if !queued {
		return false, nil
	}
	q.wakeAfterCommit(ctx)
	return true, nil
}

// Cancel withdraws the company's unsent texts with these keys.
func (q *Queue) Cancel(ctx context.Context, dedupeKeys ...string) error {
	if q == nil || q.pool == nil || len(dedupeKeys) == 0 {
		return nil
	}
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, q.pool).Exec(ctx, `UPDATE `+Table+`
		SET status = 'cancelled', updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = ANY($3) AND status = 'queued'`,
		scope.TenantID, scope.CompanyID, dedupeKeys)
	if err != nil {
		return fmt.Errorf("textqueue: cancel text: %w", err)
	}
	return nil
}

// StatusOf returns the state of one of the company's texts, "" when it was
// never queued.
func (q *Queue) StatusOf(ctx context.Context, dedupeKey string) (string, error) {
	scope := tenant.FromContext(ctx)
	var status string
	err := db.Querier(ctx, q.pool).QueryRow(ctx, `SELECT status FROM `+Table+`
		WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = $3`,
		scope.TenantID, scope.CompanyID, dedupeKey).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("textqueue: read text status: %w", err)
	}
	return status, nil
}

func (q *Queue) wakeAfterCommit(ctx context.Context) {
	notify := func() {
		select {
		case q.wake <- struct{}{}:
		default:
		}
	}
	if !db.AfterCommit(ctx, notify) {
		notify()
	}
}
