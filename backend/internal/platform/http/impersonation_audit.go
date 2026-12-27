package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	impersonationAuditTimeout = 5 * time.Second
	// auditQueueCapacity bounds the in-memory backlog of pending audit writes.
	// When the queue is full the producer persists the record synchronously
	// (with a timeout) rather than dropping it, so no impersonation event is
	// ever silently lost — at worst the request blocks briefly under extreme
	// back-pressure.
	auditQueueCapacity = 1024
	// auditWorkerCount is the number of background workers draining the queue.
	auditWorkerCount = 16
)

// impersonationAuditEvent is the queued unit of work captured from the request
// context at enqueue time (the request context may be cancelled before a worker
// picks the event up, so all required values are snapshotted here).
type impersonationAuditEvent struct {
	adminID        string
	adminRole      string
	targetTenantID string
	requestPath    string
	requestMethod  string
	requestID      string
	traceID        string
	traceState     string
	requestPhase   string
	ipAddress      string
}

// ImpersonationAuditWriter is an optional dependency injected into TenantScopeMiddleware
// to durably record platform admin impersonation events in the audit_logs table.
//
// Writes are queued onto a bounded channel drained by a fixed worker pool. This
// replaces the previous fire-and-forget goroutine-per-write design that silently
// dropped the durable DB write once a goroutine ceiling was reached. The bounded
// queue applies back-pressure instead of dropping: when the queue is saturated,
// the producer falls back to a synchronous write so every impersonation event
// yields a durable audit_logs row.
type ImpersonationAuditWriter struct {
	repo  entitystore.EntityRepository
	queue chan impersonationAuditEvent
	wg    sync.WaitGroup

	startOnce sync.Once
	// mu guards closed: WriteAsync sends only while the queue is open, and
	// Shutdown closes it under the write lock.
	mu     sync.RWMutex
	closed bool
}

// NewImpersonationAuditWriter creates a writer backed by the given repo and
// starts its background worker pool. WaitGroup ensures graceful shutdown drains
// any queued DB writes.
func NewImpersonationAuditWriter(repo entitystore.EntityRepository) *ImpersonationAuditWriter {
	w := &ImpersonationAuditWriter{
		repo:  repo,
		queue: make(chan impersonationAuditEvent, auditQueueCapacity),
	}
	w.start()
	return w
}

// start launches the worker pool once. Safe to call multiple times.
func (w *ImpersonationAuditWriter) start() {
	if w == nil || w.repo == nil {
		return
	}
	w.startOnce.Do(func() {
		w.wg.Add(auditWorkerCount)
		for i := 0; i < auditWorkerCount; i++ {
			safe.GoFunc("erp.impersonation_audit.worker", w.worker)
		}
	})
}

// worker drains queued events and persists each one durably. A panic while
// persisting one event is logged and does not stop the worker.
func (w *ImpersonationAuditWriter) worker() {
	defer w.wg.Done()
	for ev := range w.queue {
		w.persistRecovered(ev)
	}
}

func (w *ImpersonationAuditWriter) persistRecovered(ev impersonationAuditEvent) {
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(impersonationAuditContext(ev), "impersonation_audit.persist_panic", p)
		}
	}()
	w.persist(ev)
}

// WriteAsync persists an impersonation event. The event is enqueued onto a
// bounded channel for a background worker; if the queue is full the event is
// written synchronously (bounded by impersonationAuditTimeout) so it is never
// dropped. The IP address and request ID are extracted from the request context
// (set by AuditIPMiddleware / request logging) before enqueueing.
func (w *ImpersonationAuditWriter) WriteAsync(
	ctx context.Context,
	adminID, adminRole, targetTenantID, requestPath, requestMethod string,
) {
	if w == nil || w.repo == nil {
		return
	}

	// Snapshot context-derived values before the request context is cancelled.
	ev := impersonationAuditEvent{
		adminID:        adminID,
		adminRole:      adminRole,
		targetTenantID: targetTenantID,
		requestPath:    requestPath,
		requestMethod:  requestMethod,
		requestID:      logging.RequestIDFromContext(ctx),
		traceID:        logging.TraceIDFromContext(ctx),
		traceState:     logging.TraceStateFromContext(ctx),
		requestPhase:   logging.RequestPhaseFromContext(ctx),
		ipAddress:      audit.IPFromContext(ctx),
	}

	w.mu.RLock()
	queued := false
	if !w.closed {
		select {
		case w.queue <- ev:
			queued = true
		default:
			// Back-pressure: queue saturated. Persist synchronously rather than
			// dropping the event, guaranteeing a durable audit_logs row.
			logging.InfraEvent(
				ctx, slog.LevelWarn, "impersonation_audit.queue_full_sync_write",
				slog.String("admin_id", adminID),
				slog.String("target_tenant_id", targetTenantID),
				slog.Int("queue_capacity", auditQueueCapacity),
			)
		}
	}
	w.mu.RUnlock()
	if !queued {
		// Queue full, or a request still running after shutdown closed it.
		w.persist(ev)
	}
}

// persist writes a single audit event to the repository with a bounded timeout.
// Errors are logged and discarded (the durable attempt has been made).
func (w *ImpersonationAuditWriter) persist(ev impersonationAuditEvent) {
	if w == nil || w.repo == nil {
		return
	}

	writeCtx, cancel := context.WithTimeout(impersonationAuditContext(ev), impersonationAuditTimeout)
	defer cancel()

	metaJSON, _ := json.Marshal(map[string]any{
		"admin_role":     ev.adminRole,
		"request_path":   ev.requestPath,
		"request_method": ev.requestMethod,
	})

	payload := map[string]any{
		"id":          uuid.New().String(),
		"tenant_id":   ev.targetTenantID,
		"actor_id":    ev.adminID,
		"action":      "platform_admin.impersonation",
		"entity_type": "Tenant",
		"entity_id":   ev.targetTenantID,
		"request_id":  ev.requestID,
		"ip_address":  ev.ipAddress,
		"metadata":    json.RawMessage(metaJSON),
		"created_at":  time.Now(),
	}

	if _, err := w.repo.Create(writeCtx, "AuditLog", payload); err != nil {
		logging.InfraEvent(
			writeCtx, slog.LevelWarn, "impersonation_audit.write_failed",
			slog.String("admin_id", ev.adminID),
			slog.String("target_tenant_id", ev.targetTenantID),
			logging.ErrorAttr(err),
		)
	}
}

func impersonationAuditContext(ev impersonationAuditEvent) context.Context {
	ctx := logging.RootContext("http", "impersonation_audit")
	ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID: ev.targetTenantID,
		UserID:   ev.adminID,
	})
	ctx = logging.WithAuditScope(ctx, ev.targetTenantID, "", ev.adminID)
	if ev.requestID != "" {
		ctx = logging.WithRequestID(ctx, ev.requestID)
	}
	if ev.traceID != "" {
		ctx = logging.WithTraceID(ctx, ev.traceID)
	}
	if ev.traceState != "" {
		ctx = logging.WithTraceState(ctx, ev.traceState)
	}
	if ev.requestPhase != "" {
		ctx = logging.WithRequestPhase(ctx, ev.requestPhase)
	}
	if ev.ipAddress != "" {
		ctx = audit.WithIPAddress(ctx, ev.ipAddress)
	}
	return ctx
}

// Shutdown stops accepting new events and blocks until all queued audit writes
// are completed or the context expires.
func (w *ImpersonationAuditWriter) Shutdown(ctx context.Context) error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.queue)
	}
	w.mu.Unlock()
	ch := make(chan struct{})
	safe.GoFunc("erp.impersonation_audit.shutdown_wait", func() {
		defer close(ch)
		w.wg.Wait()
	})
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
