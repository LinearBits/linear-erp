package plugincaps

import (
	"context"
	"time"
)

// CapJournalRequests is finance's journal posting request ledger: any suite
// asks finance to post a journal, and finance posts it now or keeps it and
// retries, idempotent by dedupe key (journal_post_requests). A suite
// that cannot reach it (finance not built, or off for the tenant) hands the
// same request to the transactional outbox (internal/platform/journalpost).
const CapJournalRequests = "finance.journal_requests"

// JournalRequest is one journal a suite needs posted for a source record.
type JournalRequest struct {
	// SourceType names the record kind (sale, sale_void, return, payroll_run…).
	SourceType   string `json:"source_type"`
	SourceID     string `json:"source_id"`
	SourceNumber string `json:"source_number,omitempty"`
	// Entry is the journal to post; Entry.DedupeKey keys the request.
	Entry JournalEntryRequest `json:"entry"`
	// Strict: a posting the ledger refuses (a closed period, a missing
	// account) fails the request, and with it the caller's transaction,
	// instead of being kept and retried. Finance being off still keeps it.
	Strict bool `json:"strict,omitempty"`
}

// JournalReversal asks finance to undo the journal posted (or still pending)
// under DedupeKey: a pending request is cancelled, a posted journal is
// reversed by a journal posted under the reversal's own key.
type JournalReversal struct {
	// DedupeKey is the original request's key.
	DedupeKey    string    `json:"dedupe_key"`
	CompanyID    string    `json:"company_id"`
	SourceType   string    `json:"source_type"` // e.g. sale_void
	SourceID     string    `json:"source_id"`
	SourceNumber string    `json:"source_number,omitempty"`
	ReversalKey  string    `json:"reversal_key"`
	Description  string    `json:"description,omitempty"`
	Date         time.Time `json:"date"`
	// LinePrefix starts each reversing line's description ("Void: ").
	LinePrefix string `json:"line_prefix,omitempty"`
	// ReferenceType is the reversing journal's reference (the record it
	// belongs to, e.g. "sale"); SourceType when empty.
	ReferenceType string `json:"reference_type,omitempty"`
}

// JournalRequestOutcome is what a request led to.
type JournalRequestOutcome struct {
	JournalID string `json:"journal_id,omitempty"`
	// Posted: the journal is in the ledger (now, or earlier under the same key).
	Posted bool `json:"posted"`
	// Pending: kept and retried (the ledger refused it for now, or finance is
	// off for the tenant); LastError says why.
	Pending   bool   `json:"pending"`
	Cancelled bool   `json:"cancelled"`
	LastError string `json:"last_error,omitempty"`
}

// JournalRequestRecord is one row of the request ledger.
type JournalRequestRecord struct {
	ID           string    `json:"id"`
	DedupeKey    string    `json:"dedupe_key"`
	SourceType   string    `json:"source_type"`
	SourceID     string    `json:"source_id"`
	SourceNumber string    `json:"source_number,omitempty"`
	Status       string    `json:"status"`
	Attempts     int       `json:"attempts"`
	LastError    string    `json:"last_error,omitempty"`
	JournalID    string    `json:"journal_id,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// JournalRequestsPort is provided by finance.
type JournalRequestsPort interface {
	// PostOrQueue posts the journal in the caller's transaction, or keeps the
	// request pending when the ledger refuses it.
	PostOrQueue(ctx context.Context, req JournalRequest) (JournalRequestOutcome, error)
	// ReverseOrCancel undoes the journal keyed by rev.DedupeKey.
	ReverseOrCancel(ctx context.Context, rev JournalReversal) (JournalRequestOutcome, error)
	// ListRequests pages the company's requests of the given source types
	// (all when empty) and status (all when empty), newest first.
	ListRequests(ctx context.Context, sourceTypes []string, status string, limit, offset int) ([]JournalRequestRecord, int64, error)
	// RetryPending posts the company's pending requests of the given source
	// types, oldest first, up to limit.
	RetryPending(ctx context.Context, sourceTypes []string, limit int) (retried, posted int, err error)
}

// LateJournalRequest is a request finance has kept too long.
type LateJournalRequest struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	SourceType string    `json:"source_type"`
	CreatedAt  time.Time `json:"created_at"`
}

// LateJournalRequests is how many requests are late and the newest of them.
type LateJournalRequests struct {
	Count  int64                `json:"count"`
	Newest []LateJournalRequest `json:"newest,omitempty"`
}

// JournalRequestBacklogPort is the operator's side of CapJournalRequests: the
// requests of every tenant with finance on that are still not posted after age.
type JournalRequestBacklogPort interface {
	LateRequests(ctx context.Context, age time.Duration, limit int) (LateJournalRequests, error)
}
