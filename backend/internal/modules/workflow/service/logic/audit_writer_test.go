package logic

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type batchAuditFakeRepo struct {
	Repository
	mu         sync.Mutex
	batchCalls int
	single     int
	rows       []scopedAuditRow
	block      chan struct{}
}

type scopedAuditRow struct {
	tenantID  string
	companyID string
	id        string
	logicKey  string
}

func (r *batchAuditFakeRepo) CreateLogicExecution(ctx context.Context, ex *LogicExecution) error {
	if r.block != nil {
		<-r.block
	}
	scope := tenant.FromContext(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.single++
	r.rows = append(r.rows, scopedAuditRow{scope.TenantID, scope.CompanyID, ex.ID, ex.LogicKey})
	return nil
}

func (r *batchAuditFakeRepo) CreateLogicExecutionsBatch(ctx context.Context, executions []*LogicExecution) error {
	if r.block != nil {
		<-r.block
	}
	scope := tenant.FromContext(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.batchCalls++
	for _, ex := range executions {
		r.rows = append(r.rows, scopedAuditRow{scope.TenantID, scope.CompanyID, ex.ID, ex.LogicKey})
	}
	return nil
}

func TestAsyncAuditWriter_BatchesByScopeAndFlushesOnClose(t *testing.T) {
	repo := &batchAuditFakeRepo{}
	w := newAsyncAuditWriter(repo, AsyncAuditConfig{
		QueueSize:     128,
		BatchSize:     16,
		FlushInterval: 500 * time.Millisecond,
		WriteTimeout:  time.Second,
	})

	ctxA := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	ctxB := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t2", CompanyID: "c2"})

	for i := range 20 {
		ctx := ctxA
		if i%2 == 1 {
			ctx = ctxB
		}
		if !w.enqueue(ctx, &LogicExecution{ID: "e", LogicKey: "pricing.resolve", Status: logicStatusOK}) {
			t.Fatalf("enqueue %d unexpectedly dropped", i)
		}
	}
	if err := w.close(context.Background()); err != nil {
		t.Fatalf("close: %v", err)
	}

	repo.mu.Lock()
	defer repo.mu.Unlock()
	if len(repo.rows) != 20 {
		t.Fatalf("persisted %d rows, want 20", len(repo.rows))
	}
	if repo.batchCalls == 0 {
		t.Fatalf("expected batched writes, got batchCalls=0 single=%d", repo.single)
	}
	stats := w.stats()
	if stats.Enqueued != 20 || stats.Written != 20 || stats.Dropped != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestAsyncAuditWriter_DropsWhenFullWithoutBlocking(t *testing.T) {
	block := make(chan struct{})
	repo := &batchAuditFakeRepo{block: block}
	w := newAsyncAuditWriter(repo, AsyncAuditConfig{
		QueueSize:     2,
		BatchSize:     1,
		FlushInterval: 10 * time.Millisecond,
		WriteTimeout:  time.Second,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	var dropped atomic.Int32
	for range 20 {
		if !w.enqueue(ctx, &LogicExecution{ID: "x", LogicKey: "k", Status: logicStatusOK}) {
			dropped.Add(1)
		}
	}
	close(block)
	if err := w.close(context.Background()); err != nil {
		t.Fatalf("close: %v", err)
	}
	if dropped.Load() == 0 || w.stats().Dropped == 0 {
		t.Fatalf("expected non-blocking drops when queue saturated, stats=%+v", w.stats())
	}
}

// unstorable is what the database says to a text it cannot keep.
type unstorable struct{}

func (unstorable) Error() string    { return "unsupported Unicode escape sequence" }
func (unstorable) SQLState() string { return "22P05" }

// pickyAuditRepo is a database that cannot keep the runs with one id.
type pickyAuditRepo struct {
	*batchAuditFakeRepo
	bad string
	err error
}

func (r pickyAuditRepo) CreateLogicExecution(ctx context.Context, ex *LogicExecution) error {
	if ex.ID == r.bad {
		return r.err
	}
	return r.batchAuditFakeRepo.CreateLogicExecution(ctx, ex)
}

func (r pickyAuditRepo) CreateLogicExecutionsBatch(ctx context.Context, executions []*LogicExecution) error {
	for _, ex := range executions {
		if ex.ID == r.bad {
			return fmt.Errorf("insert logic executions batch: %w", r.err)
		}
	}
	return r.batchAuditFakeRepo.CreateLogicExecutionsBatch(ctx, executions)
}

// A rule may be asked about anything somebody sends. A run that cannot be kept
// for what it holds is lost alone; the other decisions of the company stay.
func TestAsyncAuditWriter_ARunThatCannotBeKeptIsLostAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		kept int
	}{
		"a text the database refuses": {unstorable{}, 3},
		"a database that is away":     {errors.New("connection refused"), 0},
	} {
		repo := pickyAuditRepo{batchAuditFakeRepo: &batchAuditFakeRepo{}, bad: "run-2", err: tc.err}
		w := newAsyncAuditWriter(repo, AsyncAuditConfig{QueueSize: 16, BatchSize: 16, FlushInterval: time.Minute, WriteTimeout: time.Second})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
		for i := range 4 {
			w.enqueue(ctx, &LogicExecution{ID: fmt.Sprintf("run-%d", i), LogicKey: "action.bookTable", Status: logicStatusOK})
		}
		if err := w.close(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(repo.rows) != tc.kept || repo.single != tc.kept {
			t.Errorf("%s: %d runs are kept, want %d", name, len(repo.rows), tc.kept)
		}
		if stats := w.stats(); stats.Written != uint64(tc.kept) || stats.Errors != uint64(4-tc.kept) {
			t.Errorf("%s: stats = %+v, want %d written and the rest counted as lost", name, stats, tc.kept)
		}
	}
}

func TestExecuteLogic_AsyncAuditFlushesBeforeListRead(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	s.EnableAsyncAudit(AsyncAuditConfig{QueueSize: 32, BatchSize: 16, FlushInterval: time.Hour})
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	ctx := authorCtx()
	for range 5 {
		resp, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{
			Input: map[string]any{"amount": 10.0}, RequirePublished: true,
		})
		if err != nil || resp.Error != "" {
			t.Fatalf("execute: %+v err=%v", resp, err)
		}
	}
	// ListLogicExecutions flushes the async queue before querying, guaranteeing read-your-writes.
	if err := s.FlushAudit(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.audits) != 5 {
		t.Fatalf("expected 5 flushed audit records, got %d", len(fake.audits))
	}
}
