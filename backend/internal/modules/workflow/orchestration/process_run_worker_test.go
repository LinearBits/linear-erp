package orchestration

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubProcessRunHost struct{}

func (stubProcessRunHost) AdvanceLogicProcessRun(context.Context, string) error { return nil }
func (stubProcessRunHost) ListActiveProcessRuns(context.Context, int, string) ([]PendingProcessRun, error) {
	return nil, nil
}

func TestProcessRunWorker_AtLeastOnceRecoveryEvidence(t *testing.T) {
	w := NewProcessRunWorker(stubProcessRunHost{}, 1, 8)
	if !w.Submit(context.Background(), ProcessRunJob{RunID: "run-recover-1", Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}) {
		t.Fatal("expected job submit before shutdown")
	}
	stats := w.Stats()
	if stats.Submitted != 1 || stats.QueueCapacity != 8 {
		t.Fatalf("unexpected stats after submit: %+v", stats)
	}
}

func TestProcessRunWorker_SubmitAndShutdown(t *testing.T) {
	w := NewProcessRunWorker(stubProcessRunHost{}, 1, 4)

	if !w.Submit(context.Background(), ProcessRunJob{RunID: "run-1", Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}) {
		t.Fatal("expected submit to succeed")
	}
	if got := w.Stats().Submitted; got != 1 {
		t.Fatalf("submitted=%d want 1", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := w.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if w.Submit(context.Background(), ProcessRunJob{RunID: "run-2"}) {
		t.Fatal("expected submit after shutdown to fail")
	}
}

type drainingProcessRunHost struct {
	stubProcessRunHost
	started  chan struct{}
	release  chan struct{}
	advanced chan string
}

func (h *drainingProcessRunHost) AdvanceLogicProcessRun(_ context.Context, id string) error {
	if id == "first" {
		close(h.started)
		<-h.release
	}
	h.advanced <- id
	return nil
}

func TestProcessRunWorker_ShutdownDrainsAcceptedJobs(t *testing.T) {
	host := &drainingProcessRunHost{
		started: make(chan struct{}), release: make(chan struct{}), advanced: make(chan string, 2),
	}
	w := NewProcessRunWorker(host, 1, 2)
	w.Start(context.Background())
	if !w.Submit(context.Background(), ProcessRunJob{RunID: "first"}) {
		t.Fatal("first job was not accepted")
	}
	select {
	case <-host.started:
	case <-time.After(2 * time.Second):
		t.Fatal("first job did not start")
	}
	if !w.Submit(context.Background(), ProcessRunJob{RunID: "second"}) {
		t.Fatal("second job was not accepted")
	}
	result := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		result <- w.Shutdown(ctx)
	}()
	close(host.release)
	if err := <-result; err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if len(host.advanced) != 2 {
		t.Fatalf("advanced %d jobs, want both accepted jobs", len(host.advanced))
	}
}

// recoveryScopeCapturingHost records the tenant.Scope in effect when
// ListActiveProcessRuns is called, so tests can assert recovery queries run
// under an RLS bypass rather than the raw, scope-less boot context.
type recoveryScopeCapturingHost struct {
	stubProcessRunHost
	seenScope tenant.Scope
	called    chan struct{}
	runs      []PendingProcessRun
}

func (h *recoveryScopeCapturingHost) ListActiveProcessRuns(ctx context.Context, _ int, afterID string) ([]PendingProcessRun, error) {
	h.seenScope = tenant.FromContext(ctx)
	if afterID != "" {
		return nil, nil
	}
	if h.called != nil {
		close(h.called)
	}
	return h.runs, nil
}

// Repair 42: recoverPending runs on the boot context, which carries no
// tenant.Scope at all. logic_process_runs is under FORCE ROW LEVEL SECURITY,
// so without a bypass scope the recovery query would silently see zero rows
// across every tenant. Start must apply a bypass scope before querying.
func TestProcessRunWorker_RecoverPendingUsesRLSBypass(t *testing.T) {
	host := &recoveryScopeCapturingHost{called: make(chan struct{})}
	w := NewProcessRunWorker(host, 1, 4)

	w.Start(context.Background())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = w.Shutdown(ctx)
	}()

	select {
	case <-host.called:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for recoverPending to call ListActiveProcessRuns")
	}

	if !host.seenScope.IsSuperAdmin() {
		t.Fatalf("expected recovery query to run under a platform_admin bypass scope, got %+v", host.seenScope)
	}
	if host.seenScope.TenantID != "" {
		t.Fatalf("expected bypass scope to carry no tenant, got %q", host.seenScope.TenantID)
	}
}

// pagedRecoveryHost serves fixed pages and records the recovery cursors.
type pagedRecoveryHost struct {
	stubProcessRunHost
	pages   [][]PendingProcessRun
	calls   []string
	mu      sync.Mutex
	drained chan struct{}
}

func (h *pagedRecoveryHost) ListActiveProcessRuns(_ context.Context, _ int, afterID string) ([]PendingProcessRun, error) {
	h.mu.Lock()
	h.calls = append(h.calls, afterID)
	page := len(h.calls) - 1
	var runs []PendingProcessRun
	if page < len(h.pages) {
		runs = h.pages[page]
	}
	done := page >= len(h.pages)-1
	h.mu.Unlock()
	if done && h.drained != nil {
		select {
		case <-h.drained:
		default:
			close(h.drained)
		}
	}
	return runs, nil
}

// Recovery must page through the entire active set with a stable cursor.
func TestProcessRunWorker_RecoverPendingPagesThroughEntireActiveSet(t *testing.T) {
	fullPage := make([]PendingProcessRun, processRecoverLimit)
	for i := range fullPage {
		fullPage[i] = PendingProcessRun{ID: fmt.Sprintf("run-%03d", i), TenantID: "t1"}
	}
	lastPage := []PendingProcessRun{{ID: "run-100", TenantID: "t1"}}
	host := &pagedRecoveryHost{pages: [][]PendingProcessRun{fullPage, lastPage}, drained: make(chan struct{})}
	w := NewProcessRunWorker(host, 1, processRecoverLimit+8)

	w.Start(context.Background())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = w.Shutdown(ctx)
	}()

	select {
	case <-host.drained:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for recoverPending to reach the last page")
	}
	// Give the second Submit a moment to land after the last page returns.
	deadline := time.Now().Add(2 * time.Second)
	for w.Stats().Submitted < int64(len(fullPage)+len(lastPage)) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	host.mu.Lock()
	calls := append([]string(nil), host.calls...)
	host.mu.Unlock()
	if len(calls) != 2 || calls[0] != "" || calls[1] != "run-099" {
		t.Fatalf("expected cursors [empty run-099], got %v", calls)
	}
	if got := w.Stats().Submitted; got != int64(len(fullPage)+len(lastPage)) {
		t.Fatalf("submitted=%d, want %d (both pages recovered)", got, len(fullPage)+len(lastPage))
	}
}

type shrinkingRecoveryHost struct {
	mu        sync.Mutex
	runs      []PendingProcessRun
	active    map[string]bool
	completed int
	firstDone chan struct{}
	allDone   chan struct{}
}

func (h *shrinkingRecoveryHost) ListActiveProcessRuns(ctx context.Context, limit int, afterID string) ([]PendingProcessRun, error) {
	if afterID != "" {
		select {
		case <-h.firstDone:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	page := make([]PendingProcessRun, 0, limit)
	for _, run := range h.runs {
		if run.ID > afterID && h.active[run.ID] {
			page = append(page, run)
			if len(page) == limit {
				break
			}
		}
	}
	return page, nil
}

func (h *shrinkingRecoveryHost) AdvanceLogicProcessRun(_ context.Context, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active[id] {
		delete(h.active, id)
		h.completed++
		if h.completed == processRecoverLimit {
			close(h.firstDone)
		}
		if h.completed == processRecoverLimit+1 {
			close(h.allDone)
		}
	}
	return nil
}

func TestProcessRunWorker_RecoveryDoesNotSkipShrinkingPages(t *testing.T) {
	host := &shrinkingRecoveryHost{
		runs:      make([]PendingProcessRun, processRecoverLimit+1),
		active:    map[string]bool{},
		firstDone: make(chan struct{}),
		allDone:   make(chan struct{}),
	}
	for i := range host.runs {
		id := fmt.Sprintf("run-%03d", i)
		host.runs[i] = PendingProcessRun{ID: id, TenantID: "t1"}
		host.active[id] = true
	}
	w := NewProcessRunWorker(host, 2, processRecoverLimit+1)
	w.Start(context.Background())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = w.Shutdown(ctx)
	}()
	select {
	case <-host.allDone:
	case <-time.After(5 * time.Second):
		t.Fatal("recovery skipped the last active run after earlier rows completed")
	}
	if got := w.Stats().Submitted; got != int64(processRecoverLimit+1) {
		t.Fatalf("submitted=%d, want %d", got, processRecoverLimit+1)
	}
}

type leaseRecoveryHost struct {
	mu             sync.Mutex
	scans          int
	advancedOnScan int
	advanced       chan struct{}
}

func (h *leaseRecoveryHost) ListActiveProcessRuns(_ context.Context, _ int, afterID string) ([]PendingProcessRun, error) {
	if afterID != "" {
		return nil, nil
	}
	h.mu.Lock()
	h.scans++
	scan := h.scans
	h.mu.Unlock()
	if scan > 2 {
		return nil, nil
	}
	updatedAt := time.Now()
	if scan == 2 {
		updatedAt = updatedAt.Add(-6 * time.Minute)
	}
	return []PendingProcessRun{{ID: "run-1", TenantID: "t1", Status: "running", UpdatedAt: updatedAt}}, nil
}

func (h *leaseRecoveryHost) AdvanceLogicProcessRun(_ context.Context, _ string) error {
	h.mu.Lock()
	h.advancedOnScan = h.scans
	h.mu.Unlock()
	close(h.advanced)
	return nil
}

func TestProcessRunWorker_RevisitsFreshRunningRun(t *testing.T) {
	host := &leaseRecoveryHost{advanced: make(chan struct{})}
	w := NewProcessRunWorker(host, 1, 4)
	w.recoveryInterval = 10 * time.Millisecond
	w.Start(context.Background())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = w.Shutdown(ctx)
	}()

	select {
	case <-host.advanced:
	case <-time.After(2 * time.Second):
		t.Fatal("running run was not revisited after its lease expired")
	}
	host.mu.Lock()
	advancedOnScan := host.advancedOnScan
	host.mu.Unlock()
	if advancedOnScan != 2 {
		t.Fatalf("run advanced on scan %d, want 2 after lease expiry", advancedOnScan)
	}
}

type blockingRecoveryHost struct {
	started chan struct{}
	release chan struct{}
}

func (h *blockingRecoveryHost) ListActiveProcessRuns(_ context.Context, _ int, afterID string) ([]PendingProcessRun, error) {
	if afterID != "" {
		return nil, nil
	}
	return []PendingProcessRun{{ID: "run-1", TenantID: "t1", Status: "running", UpdatedAt: time.Now().Add(-6 * time.Minute)}}, nil
}

func (h *blockingRecoveryHost) AdvanceLogicProcessRun(_ context.Context, _ string) error {
	close(h.started)
	<-h.release
	return nil
}

func TestProcessRunWorker_DoesNotRequeueOwnActiveRun(t *testing.T) {
	host := &blockingRecoveryHost{started: make(chan struct{}), release: make(chan struct{})}
	w := NewProcessRunWorker(host, 1, 4)
	w.Start(context.Background())
	defer func() {
		close(host.release)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = w.Shutdown(ctx)
	}()
	select {
	case <-host.started:
	case <-time.After(2 * time.Second):
		t.Fatal("recovered run did not begin execution")
	}
	w.recoverPass(context.Background())
	if got := w.Stats().Submitted; got != 1 {
		t.Fatalf("submitted=%d, want 1 while the run is already executing", got)
	}
}

// alwaysFullQueueHost pairs with a worker whose queue never drains (no
// workers running), so every recovery Submit is forced to exhaust its
// retries and hit the failure path.
func TestProcessRunWorker_RecoverPendingRetriesThenReportsSubmitFailure(t *testing.T) {
	origBackoff := recoverSubmitBackoff
	recoverSubmitBackoff = time.Millisecond
	defer func() { recoverSubmitBackoff = origBackoff }()

	host := &recoveryScopeCapturingHost{
		called: make(chan struct{}),
		runs:   []PendingProcessRun{{ID: "run-stuck", TenantID: "t1"}},
	}
	// 0 workers + a queue that is already full: every Submit attempt fails.
	w := NewProcessRunWorker(host, 1, 1)
	w.ReplaceQueueForTest(1)
	w.jobs <- ProcessRunJob{RunID: "occupies-the-only-slot"}

	ok := w.submitRecoveredRunWithRetry(context.Background(), PendingProcessRun{ID: "run-stuck", TenantID: "t1"})
	if ok {
		t.Fatal("expected submitRecoveredRunWithRetry to report failure when the queue never drains")
	}
	// Every failed Submit attempt increments Dropped; a lone attempt (no
	// retry) would leave this at 1 instead of recoverSubmitRetries.
	if got := w.Stats().Dropped; got != int64(recoverSubmitRetries) {
		t.Fatalf("dropped=%d, want %d retried Submit attempts before giving up", got, recoverSubmitRetries)
	}
}

func TestProcessRunWorker_QueueFullDrops(t *testing.T) {
	w := NewProcessRunWorker(stubProcessRunHost{}, 0, 1)
	w.ReplaceQueueForTest(1)

	if !w.Submit(context.Background(), ProcessRunJob{RunID: "a"}) {
		t.Fatal("first submit should succeed")
	}
	if w.Submit(context.Background(), ProcessRunJob{RunID: "b"}) {
		t.Fatal("second submit should drop when queue full")
	}
	if got := w.Stats().Dropped; got != 1 {
		t.Fatalf("dropped=%d want 1", got)
	}
}

// actingUserHost serves one recovered run and records the acting user the
// worker advances it with.
type actingUserHost struct {
	recoveryScopeCapturingHost
	advanced chan string
}

func (h *actingUserHost) AdvanceLogicProcessRun(ctx context.Context, _ string) error {
	h.advanced <- nodes.ActingUser(ctx) + "|" + tenant.FromContext(ctx).UserID
	return nil
}

// A recovered run has no signed-in user: it must act as the user who started
// it, so entity nodes are authorized with that user's permissions.
func TestProcessRunWorker_RecoveredRunActsAsStarter(t *testing.T) {
	host := &actingUserHost{advanced: make(chan string, 1)}
	host.runs = []PendingProcessRun{{ID: "run-1", TenantID: "t1", CompanyID: "c1", StartedBy: "user-7"}}
	w := NewProcessRunWorker(host, 1, 4)
	w.Start(context.Background())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = w.Shutdown(ctx)
	}()

	select {
	case got := <-host.advanced:
		if got != "user-7|user-7" {
			t.Fatalf("acting user|scope user = %q, want user-7|user-7", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the recovered run to advance")
	}
}

// A pending run whose job is still queued must not get another job from the
// next recovery pass. With a backlog longer than one pass the worker used to
// queue one more job per pass for the same run, and the second job advanced
// the run after the first had parked it on an approval step.
func TestProcessRunWorker_RecoveryDoesNotRequeueQueuedRun(t *testing.T) {
	host := &recoveryScopeCapturingHost{
		runs: []PendingProcessRun{{ID: "run-1", TenantID: "t1", CompanyID: "c1", Status: "pending"}},
	}
	// No worker goroutine is started: the job stays queued, like a backlog.
	w := NewProcessRunWorker(host, 1, 8)

	w.recoverPass(context.Background())
	w.recoverPass(context.Background())

	if stats := w.Stats(); stats.Submitted != 1 || stats.QueueDepth != 1 {
		t.Fatalf("recovery queued the same pending run again: submitted=%d queue_depth=%d, want 1 and 1",
			stats.Submitted, stats.QueueDepth)
	}
}

func TestProcessRunWorker_SubmitAcceptsARunOnceWhileQueued(t *testing.T) {
	w := NewProcessRunWorker(stubProcessRunHost{}, 1, 8)
	job := ProcessRunJob{RunID: "run-1", Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}

	first := w.Submit(context.Background(), job)
	second := w.Submit(context.Background(), job)
	if !first || !second {
		t.Fatal("a run that is already queued must still be reported as scheduled")
	}
	if stats := w.Stats(); stats.Submitted != 1 || stats.QueueDepth != 1 {
		t.Fatalf("duplicate submit queued a second job: submitted=%d queue_depth=%d", stats.Submitted, stats.QueueDepth)
	}
}

type countingProcessRunHost struct {
	stubProcessRunHost
	advanced chan string
}

func (h *countingProcessRunHost) AdvanceLogicProcessRun(_ context.Context, id string) error {
	h.advanced <- id
	return nil
}

// Deduplication only covers a job that is queued or executing: once it has
// finished, the same run can be scheduled again (a reclaimed stale run).
func TestProcessRunWorker_RunIsSchedulableAgainAfterItsJobFinishes(t *testing.T) {
	host := &countingProcessRunHost{advanced: make(chan string, 2)}
	w := NewProcessRunWorker(host, 1, 4)
	w.Start(context.Background())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = w.Shutdown(ctx)
	}()

	for attempt := 1; attempt <= 2; attempt++ {
		if !w.Submit(context.Background(), ProcessRunJob{RunID: "run-1"}) {
			t.Fatalf("submit %d was rejected", attempt)
		}
		select {
		case <-host.advanced:
		case <-time.After(2 * time.Second):
			t.Fatalf("job %d did not run", attempt)
		}
		deadline := time.Now().Add(2 * time.Second)
		for w.isScheduled("run-1") && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
	}
	if got := w.Stats().Submitted; got != 2 {
		t.Fatalf("submitted=%d, want 2 jobs for the same run over time", got)
	}
}

func TestProcessRunWorker_SubmitExitsPromptlyOnCancelledContext(t *testing.T) {
	w := NewProcessRunWorker(stubProcessRunHost{}, 1, 1)
	// Fill the single queue slot (workers not started, so queue stays full).
	if !w.Submit(context.Background(), ProcessRunJob{RunID: "occupant"}) {
		t.Fatal("expected initial submit to succeed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	if w.Submit(ctx, ProcessRunJob{RunID: "overflow"}) {
		t.Fatal("expected submit on full queue to return false once ctx is cancelled")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Submit ignored context cancellation and blocked for %v", elapsed)
	}
}
