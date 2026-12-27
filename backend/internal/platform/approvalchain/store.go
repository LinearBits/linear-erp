package approvalchain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxChainsPerRecordType bounds how many chains of one record type are read
// when a record is routed; a company sets up a handful.
const maxChainsPerRecordType = 200

// Match returns the active chain that routes a record of recordType for
// amount in the caller's company, or nil when none covers it. Where no chain
// does, the company's own approval rule may name the approvers (Rule).
func Match(ctx context.Context, repo plugincaps.CRUDPort, recordType string, amount float64) (*Chain, error) {
	chains, err := activeChains(ctx, repo, recordType)
	if err != nil {
		return nil, err
	}
	if chain := Select(chains, recordType, amount); chain != nil {
		return chain, nil
	}
	rule, err := ruleFor(ctx, recordType)
	if err != nil || rule == nil {
		return nil, err
	}
	return rule.Route(ctx, repo, recordType, amount)
}

// MatchAmount is Match on the amount amountOf returns, which it calls only
// when the company has an active chain or an approval rule for recordType:
// converting a foreign-currency amount needs an exchange rate a company
// without them is never asked for. It returns the chain and the amount it was
// matched on.
func MatchAmount(ctx context.Context, repo plugincaps.CRUDPort, recordType string, amountOf func() (float64, error)) (*Chain, float64, error) {
	chains, err := activeChains(ctx, repo, recordType)
	if err != nil {
		return nil, 0, err
	}
	rule, err := ruleFor(ctx, recordType)
	if err != nil || (len(chains) == 0 && rule == nil) {
		return nil, 0, err
	}
	amount, err := amountOf()
	if err != nil {
		return nil, 0, err
	}
	chain := Select(chains, recordType, amount)
	if chain == nil && rule != nil {
		if chain, err = rule.Route(ctx, repo, recordType, amount); err != nil {
			return nil, 0, err
		}
	}
	return chain, amount, nil
}

// HasActive reports whether the company has an active chain or an approval rule
// for recordType.
func HasActive(ctx context.Context, repo plugincaps.CRUDPort, recordType string) (bool, error) {
	chains, err := activeChains(ctx, repo, recordType)
	if err != nil || len(chains) > 0 {
		return len(chains) > 0, err
	}
	rule, err := ruleFor(ctx, recordType)
	return rule != nil, err
}

// activeChains lists the active chains of the caller's company for recordType.
func activeChains(ctx context.Context, repo plugincaps.CRUDPort, recordType string) ([]Chain, error) {
	scope := tenant.FromContext(ctx)
	filters := map[string]any{"record_type": recordType, "is_active": true, "__skip_total": true}
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	rows, err := repo.ListData(ctx, Entity, filters, maxChainsPerRecordType, 0)
	if err != nil {
		return nil, fmt.Errorf("list approval chains: %w", err)
	}
	chains := make([]Chain, 0, len(rows))
	for _, row := range rows {
		chain, err := FromRow(row)
		if err != nil {
			return nil, err
		}
		chains = append(chains, chain)
	}
	return chains, nil
}

// Route creates the approval request that routes a record through the active
// chain covering it (Match), and returns it. It returns nil when no chain covers
// the record: the record is then routed as it was before chains. requesterIDs
// are the users who may not decide the request. It must run in the
// transaction that submits the record.
func Route(ctx context.Context, repo plugincaps.CRUDPort, recordType, recordID, reference string, amount float64, requesterIDs []string, now time.Time) (map[string]any, error) {
	chain, err := Match(ForRecord(ctx, recordID), repo, recordType, amount)
	if err != nil || chain == nil {
		return nil, err
	}
	return Open(ctx, repo, *chain, recordType, recordID, reference, amount, requesterIDs, now)
}

// Open creates the approval request that routes a record through chain (a
// stored chain, or one the record's module builds when none is set up),
// publishes approval.requested and returns the request. It must run in the
// transaction that submits the record.
//
// A record has at most one pending request. Open takes the record's
// submission lock (LockRecord) and, when a request of the record is already
// pending (a second submission made at the same moment, or one made while the
// first still waits), returns that request instead of opening another: its
// approvers were asked already.
func Open(ctx context.Context, repo plugincaps.CRUDPort, chain Chain, recordType, recordID, reference string, amount float64, requesterIDs []string, now time.Time) (map[string]any, error) {
	if err := LockRecord(ctx, recordType, recordID); err != nil {
		return nil, err
	}
	if pending, err := PendingRequest(ctx, repo, recordType, recordID); err != nil || pending != nil {
		return pending, err
	}
	requesterIDs, err := WithKeyOwners(ctx, requesterIDs)
	if err != nil {
		return nil, err
	}
	record, err := NewRequest(chain, recordType, recordID, requesterIDs, now)
	if err != nil {
		return nil, err
	}
	payload := record["raw_payload"].(map[string]any)
	payload["amount"] = amount
	if reference = strings.TrimSpace(reference); reference != "" {
		payload["reference"] = reference
	}
	scope := tenant.FromContext(ctx)
	record["tenant_id"] = scope.TenantID
	record["company_id"] = scope.CompanyID
	created, err := CreateRequest(ctx, repo, record)
	if err != nil {
		return nil, fmt.Errorf("create approval request for %s %s: %w", recordType, recordID, err)
	}
	if err := PublishRequested(ctx, created); err != nil {
		return nil, err
	}
	return created, nil
}

// onePendingIndex allows one pending request per record.
const onePendingIndex = "idx_approval_workflows_one_pending_per_record"

// CreateRequest stores a record's pending request. At repeatable read a
// submission that waited in LockRecord still reads the snapshot from before the
// wait, so it misses the request the other one opened and the index refuses its
// own. Its transaction then runs again and finds that request.
func CreateRequest(ctx context.Context, repo plugincaps.CRUDPort, record map[string]any) (map[string]any, error) {
	created, err := repo.Create(ctx, RequestEntity, record)
	if pgerr.IsUniqueViolationOf(err, onePendingIndex) && db.TxFromContext(ctx) != nil {
		return nil, errors.Join(db.ErrStaleSnapshot, err)
	}
	return created, err
}

// LockRecord makes the submissions of one record for approval take turns: it
// holds a transaction-level advisory lock on the record until ctx's
// transaction ends. Reading "is a request pending?" under a row lock is not
// enough: while no request exists there is no row to lock, so two submissions
// made at the same moment would both find none and each open one. Without a
// transaction in ctx there is nothing to hold the lock for; the unique index
// on pending requests (one per record) is then the only guard.
func LockRecord(ctx context.Context, recordType, recordID string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	key := strings.Join([]string{"approval-request", scope.TenantID, scope.CompanyID, strings.ToLower(strings.TrimSpace(recordType)), strings.TrimSpace(recordID)}, "|")
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		return fmt.Errorf("lock %s %s for approval: %w", recordType, recordID, err)
	}
	return nil
}

// PendingRequest returns the pending approval request of a record in the
// caller's company under a row lock that lasts until the transaction ends, or
// nil when none is pending.
func PendingRequest(ctx context.Context, repo plugincaps.CRUDPort, recordType, recordID string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	filters := map[string]any{"entity_type": recordType, "entity_id": recordID, "status": StatusPending}
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	rows, _, err := repo.ListForUpdate(ctx, RequestEntity, filters, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("read pending approval request of %s %s: %w", recordType, recordID, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// Outcome applies a chain request's final decision (approved, or rejected
// with the approver's reason) to its record. It runs in the transaction that
// records the decision, so the record moves if and only if the decision
// commits. The chain's approvers are the authority: an outcome does not ask
// for the record's own approve permission. An outcome registered with
// HandlesCancellation also receives StatusCancelled when an administrator
// cancelled the request; any other outcome then receives a rejection with
// the cancellation as its reason, so the record is sent back rather than left
// waiting for a decision that will never come.
type Outcome func(ctx context.Context, recordID, decision, reason string) error

// OutcomeOption configures a registered outcome.
type OutcomeOption func(*registeredOutcome)

// HandlesCancellation marks an outcome that takes StatusCancelled itself.
func HandlesCancellation() OutcomeOption {
	return func(o *registeredOutcome) { o.cancels = true }
}

type registeredOutcome struct {
	apply   Outcome
	cancels bool
}

var (
	outcomesMu sync.RWMutex
	outcomes   = map[string]registeredOutcome{}
)

// RegisterOutcome sets how a closed chain request of recordType moves its
// record. The module that owns the record registers it when it starts.
func RegisterOutcome(recordType string, outcome Outcome, opts ...OutcomeOption) {
	registered := registeredOutcome{apply: outcome}
	for _, opt := range opts {
		opt(&registered)
	}
	outcomesMu.Lock()
	defer outcomesMu.Unlock()
	outcomes[recordType] = registered
}

// HasOutcome reports whether a module registered how a closed request about a
// record of recordType moves the record.
func HasOutcome(recordType string) bool {
	outcomesMu.RLock()
	defer outcomesMu.RUnlock()
	return outcomes[strings.TrimSpace(recordType)].apply != nil
}

// ApplyOutcome moves the record of a chain request that was just closed with
// decision. A record type without a registered outcome is an error: its
// requests would close while the record stays where it was.
func ApplyOutcome(ctx context.Context, row map[string]any, decision string) error {
	recordType := strings.TrimSpace(conv.AsString(row["entity_type"]))
	outcomesMu.RLock()
	outcome := outcomes[recordType]
	outcomesMu.RUnlock()
	if outcome.apply == nil {
		return fmt.Errorf("no approval outcome is registered for %s", recordType)
	}
	reason := ClosingReason(row)
	if decision == StatusCancelled && !outcome.cancels {
		decision, reason = StatusRejected, CancellationReason(reason)
	}
	return outcome.apply(ctx, conv.AsString(row["entity_id"]), decision, reason)
}

// CancellationReason is the reason a record is sent back with when its
// approval request was cancelled rather than decided: the fact, and the
// canceller's own words when they gave any.
func CancellationReason(reason string) string {
	const cancelled = "The approval request was cancelled."
	if reason = strings.TrimSpace(reason); reason == "" {
		return cancelled
	}
	return cancelled + " " + reason
}
