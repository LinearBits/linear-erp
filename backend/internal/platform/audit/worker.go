package audit

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	defaultWorkerCount = 4
	defaultQueueSize   = 1000

	// writeTimeout bounds a single audit Create so a hung DB call cannot
	// monopolize a worker indefinitely and drain the (small) worker pool.
	// Defense-in-depth on top of the pool's server-side statement_timeout.
	writeTimeout = 5 * time.Second

	// An actor's name is read once and reused for actorCacheTTL, so naming
	// the actor costs one user read per actor, not one per audit row.
	actorCacheTTL  = 10 * time.Minute
	actorCacheSize = 4096
)

// actorName is what an audit row says about who acted, as resolved from the
// user record; empty when the actor is not a user the tenant can read.
type actorName struct {
	name, email string
	expires     time.Time
}

// WorkItem is a single audit write request. The payload is ready for repo.Create.
type WorkItem struct {
	Payload   map[string]any
	TenantID  string
	CompanyID string
	UserID    string
	RequestID string
}

// WorkerPool runs a bounded set of workers that persist audit entries. Submit
// enqueues without blocking the caller when there is capacity; a full queue
// spills the write onto the same repository so compliance events are not dropped.
type WorkerPool struct {
	repo      entitystore.EntityRepository
	work      chan WorkItem
	wg        sync.WaitGroup
	closed    bool
	mu        sync.Mutex
	workers   int
	submitted atomic.Int64
	dropped   atomic.Int64
	written   atomic.Int64
	failed    atomic.Int64
	cancel    context.CancelFunc
	ctx       context.Context
	actorsMu  sync.Mutex
	actors    map[string]actorName
}

// Stats is a point-in-time snapshot of audit worker counters.
type Stats struct {
	Submitted     int64   `json:"submitted"`
	Dropped       int64   `json:"dropped"`
	Written       int64   `json:"written"`
	Failed        int64   `json:"failed"`
	QueueDepth    int     `json:"queue_depth"`
	QueueCapacity int     `json:"queue_capacity"`
	DropRatio     float64 `json:"drop_ratio"`
}

// NewWorkerPool creates a pool with the given worker count and queue size.
// Call Start to begin processing, then Shutdown before process exit.
func NewWorkerPool(repo entitystore.EntityRepository, workers, queueSize int) *WorkerPool {
	if workers <= 0 {
		workers = defaultWorkerCount
	}
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}
	ctx, cancel := context.WithCancel(logging.RootContext("audit", "worker_pool"))
	return &WorkerPool{
		repo:    repo,
		work:    make(chan WorkItem, queueSize),
		workers: workers,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Start begins the worker goroutines. Call this after construction.
func (p *WorkerPool) Start() {
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		safe.GoFunc("erp.audit.worker", p.worker)
	}
}

// Submit enqueues an audit write. When the queue is full the item is written
// synchronously (spill) so compliance events are not discarded. Dropped is
// reserved for shutdown or a failed spill with no repository.
func (p *WorkerPool) Submit(item WorkItem) bool {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return false
	}
	select {
	case p.work <- item:
		p.submitted.Add(1)
		observability.RecordAuditEvent("submitted")
		observability.SetAuditQueueStats(len(p.work), cap(p.work))
		p.mu.Unlock()
		return true
	default:
		p.mu.Unlock()
	}
	if p.repo == nil {
		p.dropped.Add(1)
		observability.RecordAuditEvent("dropped")
		actx := logging.RootContext("audit", "worker_pool")
		logging.InfraEvent(
			actx, slog.LevelError, "audit.queue_full_entries_dropped",
			slog.Int64("dropped_total", p.dropped.Load()),
			slog.Int("queue_cap", cap(p.work)),
			slog.String("action", "increase_audit_worker_queue_size_or_reduce_event_rate"),
		)
		return false
	}
	if err := p.write(item); err != nil {
		p.dropped.Add(1)
		observability.RecordAuditEvent("dropped")
		logging.InfraEvent(
			p.itemContext(item), slog.LevelError, "audit.queue_full_spill_failed",
			logging.ErrorAttr(err),
			slog.Int64("dropped_total", p.dropped.Load()),
		)
		return false
	}
	p.submitted.Add(1)
	p.written.Add(1)
	observability.RecordAuditEvent("submitted")
	observability.RecordAuditEvent("written")
	return true
}

// Shutdown stops accepting new work, drains the queue, and waits for workers
// to finish. Uses the given context for the drain timeout.
func (p *WorkerPool) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.mu.Unlock()

	close(p.work)
	done := make(chan struct{})
	safe.GoFunc("erp.audit.shutdown_wait", func() {
		defer close(done)
		p.wg.Wait()
	})

	var result error
	select {
	case <-done:
	case <-ctx.Done():
		sctx := logging.WithOperation(ctx, "audit", "shutdown")
		logging.InfraEvent(sctx, slog.LevelWarn, "audit.shutdown_timeout")
		result = ctx.Err()
	}
	p.cancel()
	return result
}

// Stats returns an atomic snapshot of worker queue/write counters.
func (p *WorkerPool) Stats() Stats {
	submitted := p.submitted.Load()
	dropped := p.dropped.Load()
	totalAttempts := submitted + dropped
	dropRatio := 0.0
	if totalAttempts > 0 {
		dropRatio = float64(dropped) / float64(totalAttempts)
	}
	return Stats{
		Submitted:     submitted,
		Dropped:       dropped,
		Written:       p.written.Load(),
		Failed:        p.failed.Load(),
		QueueDepth:    len(p.work),
		QueueCapacity: cap(p.work),
		DropRatio:     dropRatio,
	}
}

func (p *WorkerPool) worker() {
	defer p.wg.Done()
	for item := range p.work {
		err := p.write(item)
		if err != nil {
			p.failed.Add(1)
			observability.RecordAuditEvent("failed")
			logging.InfraEvent(
				p.itemContext(item), slog.LevelWarn, "audit.write_failed",
				logging.ErrorAttr(err),
				slog.Int64("failed_total", p.failed.Load()),
			)
			continue
		}
		p.written.Add(1)
		observability.RecordAuditEvent("written")
		observability.SetAuditQueueStats(len(p.work), cap(p.work))
	}
}

// write persists one item; a panic is converted to an error so it is counted
// as a failed write instead of killing the worker (and with it, the process).
func (p *WorkerPool) write(item WorkItem) (err error) {
	itemCtx, cancel := context.WithTimeout(p.itemContext(item), writeTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			logging.LogPanic(itemCtx, "audit.write_panic", r)
			err = fmt.Errorf("audit write panic: %v", r)
		}
	}()
	p.nameActor(itemCtx, item)
	_, err = p.repo.Create(itemCtx, auditLogEntity, item.Payload)
	return err
}

// nameActor writes the actor's name and email on the row: the request carries
// only the actor's id, and a feed reading "Someone created ..." helps nobody.
// A row that already names its actor is left as it is.
func (p *WorkerPool) nameActor(ctx context.Context, item WorkItem) {
	if item.UserID == "" || item.Payload == nil || item.Payload["user_name"] != nil {
		return
	}
	actor := p.actor(ctx, item.TenantID, item.UserID)
	if actor.name != "" {
		item.Payload["user_name"] = actor.name
	}
	if actor.email != "" {
		item.Payload["user_email"] = actor.email
	}
}

// actor resolves a user's name (the e-mail address when no name is recorded)
// through the cache. A user that cannot be read is remembered as nameless for
// the same time, so a till session or a removed account costs one read too.
func (p *WorkerPool) actor(ctx context.Context, tenantID, userID string) actorName {
	key := tenantID + "|" + userID
	now := time.Now()
	p.actorsMu.Lock()
	cached, ok := p.actors[key]
	p.actorsMu.Unlock()
	if ok && now.Before(cached.expires) {
		return cached
	}
	resolved := actorName{expires: now.Add(actorCacheTTL)}
	if row, err := p.repo.Get(ctx, "User", userID); err == nil && row != nil {
		resolved.email, _ = row["email"].(string)
		if resolved.name, _ = row["full_name"].(string); strings.TrimSpace(resolved.name) == "" {
			resolved.name = resolved.email
		}
	}
	p.actorsMu.Lock()
	if p.actors == nil || len(p.actors) >= actorCacheSize {
		p.actors = make(map[string]actorName)
	}
	p.actors[key] = resolved
	p.actorsMu.Unlock()
	return resolved
}

func (p *WorkerPool) itemContext(item WorkItem) context.Context {
	ctx := p.ctx
	if item.RequestID != "" {
		ctx = logging.WithRequestID(ctx, item.RequestID)
	}
	if item.TenantID != "" {
		ctx = logging.WithTenantID(ctx, item.TenantID)
	}
	if item.CompanyID != "" {
		ctx = logging.WithCompanyID(ctx, item.CompanyID)
	}
	if item.UserID != "" {
		ctx = logging.WithUserID(ctx, item.UserID)
	}
	if item.TenantID != "" || item.CompanyID != "" || item.UserID != "" {
		ctx = tenant.WithScope(ctx, tenant.Scope{
			TenantID:  item.TenantID,
			CompanyID: item.CompanyID,
			UserID:    item.UserID,
		})
	}
	return ctx
}
