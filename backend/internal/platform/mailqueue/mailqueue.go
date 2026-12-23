// Package mailqueue sends the ERP's email to people outside the workspace:
// ticket replies, booking confirmations and reminders, scheduled reports.
//
// A module calls Enqueue inside the transaction of the change the mail is
// about. The mail is stored with that change (outbound_emails) and one worker
// sends it afterwards, so a slow or failing mail server never holds a request
// or an event handler open, and nothing leaves for a change that was rolled
// back. DedupeKey names the event, so handling the same event twice queues one
// mail, and the worker retries a passing failure with one idempotency key.
package mailqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Table is the queue's table.
const Table = "outbound_emails"

// DefaultLifetime is how long after SendAt a mail is still worth sending.
const DefaultLifetime = 48 * time.Hour

// Statuses of a queued mail.
const (
	StatusQueued    = "queued"
	StatusSending   = "sending"
	StatusSent      = "sent"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// Mail is one email to one person.
type Mail struct {
	// DedupeKey names the event in this company: "ticket_reply:<comment id>".
	DedupeKey string
	// Kind picks the Handler that is asked before the mail leaves and told how
	// it went.
	Kind       string
	EntityType string
	EntityID   string

	To       string
	FromName string
	ReplyTo  string
	Subject  string
	HTML     string
	Text     string

	Attachments []email.Attachment

	// SendAt is when the mail may leave; zero is now.
	SendAt time.Time
	// ExpiresAt is when the mail is too late to send; zero is DefaultLifetime
	// after SendAt.
	ExpiresAt time.Time
}

// Stored is a mail as the queue holds it.
type Stored struct {
	ID         string
	TenantID   string
	CompanyID  string
	DedupeKey  string
	Kind       string
	EntityType string
	EntityID   string
	To         string
	Attempts   int
}

// Outcome is how a mail ended.
type Outcome struct {
	// Status is StatusSent, StatusFailed or StatusCancelled.
	Status string
	// Reason says in plain words why a mail failed; empty when sent.
	Reason string
	At     time.Time
}

// Handler is what a module does around its own kind of mail. Both hooks run in
// the scope of the mail's tenant and company.
type Handler struct {
	// StillWanted is asked just before the mail leaves; false cancels it (the
	// booking was cancelled meanwhile). Nil always sends.
	StillWanted func(ctx context.Context, m Stored) (bool, error)
	// Settled runs in the transaction that records the outcome.
	Settled func(ctx context.Context, m Stored, outcome Outcome) error
}

// Mailer sends a message; *email.Service is one.
type Mailer interface {
	Available() bool
	SendMessage(ctx context.Context, message email.Message) (string, error)
}

// Queue stores mails and sends them.
type Queue struct {
	pool   db.Pool
	tx     db.TxManager
	mailer Mailer
	now    func() time.Time
	wake   chan struct{}

	mu       sync.RWMutex
	handlers map[string]Handler
}

// New returns a queue over pool that sends through mailer.
func New(pool db.Pool, tx db.TxManager, mailer Mailer, now func() time.Time) *Queue {
	if now == nil {
		now = time.Now
	}
	return &Queue{
		pool: pool, tx: tx, mailer: mailer, now: now,
		wake: make(chan struct{}, 1), handlers: map[string]Handler{},
	}
}

// Available reports whether email is configured. A caller that has to tell its
// user "this was not emailed" asks before it enqueues.
func (q *Queue) Available() bool {
	return q != nil && q.pool != nil && q.mailer != nil && q.mailer.Available()
}

// Handle registers the hooks of a kind of mail.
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

// ValidAddress returns address trimmed when it is one bare email address, and
// "" otherwise.
func ValidAddress(address string) string {
	address = strings.TrimSpace(address)
	parsed, err := mail.ParseAddress(address)
	if err != nil || parsed.Address != address || len(address) > 254 {
		return ""
	}
	return address
}

// SingleLine folds text into one line for a subject or a sender name.
func SingleLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

type storedAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
	Content     []byte `json:"content"`
}

// Enqueue stores m for the scope's company, in the caller's transaction when
// there is one, and reports whether it was new: a mail with the same DedupeKey
// is not stored twice, whatever became of the first.
func (q *Queue) Enqueue(ctx context.Context, m Mail) (bool, error) {
	return q.insert(ctx, m, `ON CONFLICT (tenant_id, company_id, dedupe_key) DO NOTHING`)
}

// Schedule stores m like Enqueue, and replaces an earlier mail of the same
// DedupeKey that has not been sent: a reminder moves with its booking. A mail
// that was sent, or is being sent, stays as it is.
func (q *Queue) Schedule(ctx context.Context, m Mail) (bool, error) {
	return q.insert(ctx, m, `ON CONFLICT (tenant_id, company_id, dedupe_key) DO UPDATE SET
			kind = EXCLUDED.kind, entity_type = EXCLUDED.entity_type, entity_id = EXCLUDED.entity_id,
			recipient = EXCLUDED.recipient, from_name = EXCLUDED.from_name, reply_to = EXCLUDED.reply_to,
			subject = EXCLUDED.subject, html_body = EXCLUDED.html_body, text_body = EXCLUDED.text_body,
			attachments = EXCLUDED.attachments, status = 'queued', attempts = 0, round = `+Table+`.round + 1, error = '', claimed_at = NULL,
			send_at = EXCLUDED.send_at, expires_at = EXCLUDED.expires_at, updated_at = now()
		WHERE `+Table+`.status IN ('queued', 'failed', 'cancelled')`)
}

func (q *Queue) insert(ctx context.Context, m Mail, onConflict string) (bool, error) {
	if q == nil || q.pool == nil {
		return false, errors.New("mailqueue: the mail queue is not configured")
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return false, errors.New("mailqueue: a mail needs a tenant and a company")
	}
	to := ValidAddress(m.To)
	switch {
	case to == "":
		return false, errors.New("mailqueue: the mail has no valid recipient")
	case m.DedupeKey == "" || m.Kind == "":
		return false, errors.New("mailqueue: the mail needs a dedupe key and a kind")
	case strings.TrimSpace(m.Subject) == "" || (m.HTML == "" && m.Text == ""):
		return false, errors.New("mailqueue: the mail needs a subject and a body")
	}
	attachments := make([]storedAttachment, 0, len(m.Attachments))
	for _, a := range m.Attachments {
		attachments = append(attachments, storedAttachment(a))
	}
	packed, err := json.Marshal(attachments)
	if err != nil {
		return false, fmt.Errorf("mailqueue: attachments: %w", err)
	}
	sendAt := m.SendAt
	if sendAt.IsZero() {
		sendAt = q.now()
	}
	expiresAt := m.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = sendAt.Add(DefaultLifetime)
	}
	tag, err := db.Querier(ctx, q.pool).Exec(ctx, `INSERT INTO `+Table+` (
			tenant_id, company_id, dedupe_key, kind, entity_type, entity_id, recipient, from_name, reply_to,
			subject, html_body, text_body, attachments, send_at, expires_at, created_by_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, NULLIF($16, ''))
		`+onConflict,
		scope.TenantID, scope.CompanyID, m.DedupeKey, m.Kind, m.EntityType, m.EntityID, to,
		SingleLine(m.FromName), ValidAddress(m.ReplyTo), SingleLine(m.Subject), m.HTML, m.Text, packed,
		sendAt, expiresAt, scope.UserID)
	if err != nil {
		return false, fmt.Errorf("mailqueue: store mail: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	q.wakeAfterCommit(ctx)
	return true, nil
}

// Cancel withdraws the company's unsent mails with these keys.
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
		return fmt.Errorf("mailqueue: cancel mail: %w", err)
	}
	return nil
}

// Retry queues a failed mail of the company again and reports whether there
// was one. A mail that is queued, on its way or sent is left alone, so pressing
// the button twice sends one mail. to replaces the address when it is not
// empty: the first one may have been wrong.
func (q *Queue) Retry(ctx context.Context, dedupeKey, to string) (bool, error) {
	if q == nil || q.pool == nil {
		return false, errors.New("mailqueue: the mail queue is not configured")
	}
	scope := tenant.FromContext(ctx)
	now := q.now()
	tag, err := db.Querier(ctx, q.pool).Exec(ctx, `UPDATE `+Table+`
		SET status = 'queued', attempts = 0, round = round + 1, error = '', claimed_at = NULL,
			recipient = COALESCE(NULLIF($4, ''), recipient), send_at = $5, expires_at = $6, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = $3 AND status = 'failed'`,
		scope.TenantID, scope.CompanyID, dedupeKey, ValidAddress(to), now, now.Add(DefaultLifetime))
	if err != nil {
		return false, fmt.Errorf("mailqueue: retry mail: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	q.wakeAfterCommit(ctx)
	return true, nil
}

// StatusOf returns the state of one of the company's mails, "" when it was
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
		return "", fmt.Errorf("mailqueue: read mail status: %w", err)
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
