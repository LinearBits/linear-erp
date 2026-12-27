package logic

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// BatchExecutionRepository is an optional extension of Repository that persists
// multiple logic_executions rows in a single SQL round-trip for one tenant+company scope.
type BatchExecutionRepository interface {
	CreateLogicExecutionsBatch(ctx context.Context, executions []*LogicExecution) error
}

// AsyncAuditConfig configures the background batched writer for logic_executions.
type AsyncAuditConfig struct {
	QueueSize     int
	BatchSize     int
	FlushInterval time.Duration
	WriteTimeout  time.Duration
}

// DefaultAsyncAuditConfig returns production defaults sized for high-throughput
// POS and workflow bursts without delaying the evaluation hot path.
func DefaultAsyncAuditConfig() AsyncAuditConfig {
	return AsyncAuditConfig{
		QueueSize:     4096,
		BatchSize:     64,
		FlushInterval: 25 * time.Millisecond,
		WriteTimeout:  5 * time.Second,
	}
}

// AsyncAuditStats exposes writer counters for observability and tests.
type AsyncAuditStats struct {
	Enqueued uint64
	Written  uint64
	Dropped  uint64
	Errors   uint64
}

type queuedAudit struct {
	scope tenant.Scope
	ex    *LogicExecution
}

type asyncAuditWriter struct {
	repo          Repository
	batchSize     int
	flushInterval time.Duration
	writeTimeout  time.Duration

	mu       sync.RWMutex
	closed   bool
	queue    chan queuedAudit
	flushReq chan chan struct{}
	stop     chan struct{}
	done     chan struct{}

	enqueued atomic.Uint64
	written  atomic.Uint64
	dropped  atomic.Uint64
	errCount atomic.Uint64
}

func newAsyncAuditWriter(repo Repository, cfg AsyncAuditConfig) *asyncAuditWriter {
	if repo == nil {
		return nil
	}
	defaults := DefaultAsyncAuditConfig()
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = defaults.QueueSize
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaults.BatchSize
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = defaults.FlushInterval
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = defaults.WriteTimeout
	}
	w := &asyncAuditWriter{
		repo:          repo,
		batchSize:     cfg.BatchSize,
		flushInterval: cfg.FlushInterval,
		writeTimeout:  cfg.WriteTimeout,
		queue:         make(chan queuedAudit, cfg.QueueSize),
		flushReq:      make(chan chan struct{}, 16),
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
	}
	safe.GoFunc("workflow.logic.audit_writer", w.run)
	return w
}

func (w *asyncAuditWriter) enqueue(ctx context.Context, ex *LogicExecution) bool {
	if w == nil || ex == nil {
		return false
	}
	scope := tenant.FromContext(ctx)
	w.mu.RLock()
	if w.closed {
		w.mu.RUnlock()
		return false
	}
	select {
	case w.queue <- queuedAudit{scope: scope, ex: ex}:
		w.mu.RUnlock()
		w.enqueued.Add(1)
		return true
	default:
		w.mu.RUnlock()
		dropped := w.dropped.Add(1)
		if dropped == 1 || dropped%100 == 0 {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "workflow.logic.audit_queue_full",
				slog.Uint64("dropped_total", dropped),
				slog.String("logic_key", ex.LogicKey),
				slog.String(logging.FieldFailureLocation, "workflow.logic.asyncAuditWriter.enqueue"),
			)
		}
		return false
	}
}

func (w *asyncAuditWriter) flush(ctx context.Context) error {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	closed := w.closed
	w.mu.RUnlock()
	if closed {
		select {
		case <-w.done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	ack := make(chan struct{})
	select {
	case w.flushReq <- ack:
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-ack:
		return nil
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *asyncAuditWriter) close(ctx context.Context) error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.stop)
	}
	w.mu.Unlock()
	if ctx == nil {
		<-w.done
		return nil
	}
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *asyncAuditWriter) stats() AsyncAuditStats {
	if w == nil {
		return AsyncAuditStats{}
	}
	return AsyncAuditStats{
		Enqueued: w.enqueued.Load(),
		Written:  w.written.Load(),
		Dropped:  w.dropped.Load(),
		Errors:   w.errCount.Load(),
	}
}

func (w *asyncAuditWriter) run() {
	defer close(w.done)
	ticker := time.NewTicker(w.flushInterval)
	defer ticker.Stop()

	batch := make([]queuedAudit, 0, w.batchSize)
	flushBatch := func() {
		if len(batch) == 0 {
			return
		}
		w.persistBatch(batch)
		batch = batch[:0]
	}

	drainQueue := func() {
		for {
			select {
			case item := <-w.queue:
				batch = append(batch, item)
				if len(batch) >= w.batchSize {
					flushBatch()
				}
			default:
				flushBatch()
				return
			}
		}
	}

	for {
		select {
		case item := <-w.queue:
			batch = append(batch, item)
			if len(batch) >= w.batchSize {
				flushBatch()
			}
		case <-ticker.C:
			flushBatch()
		case ack := <-w.flushReq:
			drainQueue()
			close(ack)
		case <-w.stop:
			drainQueue()
			for {
				select {
				case ack := <-w.flushReq:
					close(ack)
				default:
					return
				}
			}
		}
	}
}

type scopePair struct {
	tenantID  string
	companyID string
}

func (w *asyncAuditWriter) persistBatch(batch []queuedAudit) {
	if len(batch) == 0 {
		return
	}
	// Group by (tenantID, companyID) so each batch runs under one RLS scope.
	order := make([]scopePair, 0, 4)
	groups := make(map[scopePair][]queuedAudit, 4)
	for _, item := range batch {
		k := scopePair{tenantID: item.scope.TenantID, companyID: item.scope.CompanyID}
		if _, exists := groups[k]; !exists {
			order = append(order, k)
		}
		groups[k] = append(groups[k], item)
	}

	batchRepo, supportsBatch := w.repo.(BatchExecutionRepository)
	for _, k := range order {
		items := groups[k]
		writeCtx, cancel := context.WithTimeout(
			tenant.WithScope(logging.RootContext("workflow", "logic_audit_writer"), items[0].scope),
			w.writeTimeout,
		)
		if supportsBatch && len(items) > 1 && w.persistTogether(writeCtx, batchRepo, items) {
			cancel()
			continue
		}
		for _, item := range items {
			if err := w.repo.CreateLogicExecution(writeCtx, item.ex); err != nil {
				w.errCount.Add(1)
				logging.InfraEvent(
					writeCtx, slog.LevelError, "workflow.logic.persist_execution_audit_failed",
					logging.ErrorAttr(err),
					slog.String("logic_key", item.ex.LogicKey),
					slog.String("status", item.ex.Status),
					slog.String(logging.FieldFailureLocation, "workflow.logic.asyncAuditWriter.persistBatch"),
					slog.String(logging.FieldFailureStep, "create_execution"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
					slog.String("module", "workflow"),
					slog.String("operation", "record_logic_execution"),
				)
			} else {
				w.written.Add(1)
			}
		}
		cancel()
	}
}

// persistTogether stores the runs of one company in one statement. It is false
// when the database refused them for what one of them holds: each is then
// stored by itself, so that one run does not take the others with it.
func (w *asyncAuditWriter) persistTogether(ctx context.Context, repo BatchExecutionRepository, items []queuedAudit) bool {
	execs := make([]*LogicExecution, len(items))
	for i := range items {
		execs[i] = items[i].ex
	}
	err := repo.CreateLogicExecutionsBatch(ctx, execs)
	if err == nil {
		w.written.Add(uint64(len(execs)))
		return true
	}
	var refused interface{ SQLState() string }
	if errors.As(err, &refused) && strings.HasPrefix(refused.SQLState(), "22") {
		return false
	}
	w.errCount.Add(uint64(len(execs)))
	logging.InfraEvent(
		ctx, slog.LevelError, "workflow.logic.persist_execution_audit_batch_failed",
		logging.ErrorAttr(err),
		slog.Int("batch_size", len(execs)),
		slog.String(logging.FieldFailureLocation, "workflow.logic.asyncAuditWriter.persistBatch"),
		slog.String(logging.FieldFailureStep, "create_execution_batch"),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		slog.String("module", "workflow"),
		slog.String("operation", "record_logic_execution_batch"),
	)
	return true
}
