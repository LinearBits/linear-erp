package workflowsvc

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	// runUpdateInterval is how often the changes of a run are pushed to its
	// watchers. Changes within one interval travel in one message, so a run of
	// hundreds of quick nodes sends a handful of messages, not two per node.
	runUpdateInterval = 100 * time.Millisecond
	// runProgressSaveInterval is the shortest time between two writes of a
	// run's node results while it executes. A run shorter than this is stored
	// once, when it ends.
	runProgressSaveInterval = time.Second
	// runProgressSaveShare bounds what storing progress may cost: after a
	// write that took d the next one waits at least d times this, so a run
	// with megabytes of node data spends a few percent of its time on it.
	runProgressSaveShare = 20
)

// RunUpdate is one change of a run's state, pushed to whoever watches the
// workflow while the run executes. NodeExecutions holds the nodes whose state
// changed since the previous update of the same execution, in execution order;
// a watcher merges them by node id. A node appears as pending when the run
// starts, executing while it runs, and with its record once it finished
// (completed, error or skipped).
type RunUpdate struct {
	TenantID       string
	ExecutionID    string
	WorkflowID     string
	Status         string
	Error          string
	NodeExecutions []wftypes.NodeExecution
}

// RunFeed is where the service reports its runs to the rest of the system:
// live updates for the studio and the run pages, and the domain events other
// modules and notifications subscribe to.
type RunFeed interface {
	// RunUpdated must not block: it is called while the run executes.
	RunUpdated(update RunUpdate)
	// RunEnded publishes the run's domain event.
	RunEnded(ctx context.Context, event RunEvent) error
}

// runProgress follows one run while it executes. It is the executor's
// observer: it keeps the latest state of every node, pushes changes to the
// feed in small batches and stores the node results now and then, so a run
// can be watched while it happens and read mid-way from GET /executions/{id}.
//
// The executor calls it on the goroutine that runs the workflow; pushing and
// storing happen on a goroutine of its own, so neither slows a node down.
// Every node record is copied when it arrives: a later node may still hold
// (and change) the values the record points at.
type runProgress struct {
	wfexec.NoopRunObserver
	svc         *Service
	ctx         context.Context
	tenantID    string
	executionID string
	workflowID  string

	mu sync.Mutex
	// order is the run's plan and nodes the latest state of each node in it.
	order []string
	nodes map[string]wftypes.NodeExecution
	// changed are the nodes not yet pushed; unsaved says the store is behind.
	changed map[string]bool
	unsaved bool

	wake     chan struct{}
	stopOnce sync.Once
	stopped  chan struct{}
	finished chan struct{}
}

// watchRun starts following a run that is about to execute. The caller must
// call stop before it records the run's outcome; what was not pushed by then
// (takeChanged) travels with the announcement of the run's end.
func (s *Service) watchRun(run *reservedRun) *runProgress {
	p := &runProgress{
		svc:         s,
		ctx:         run.base,
		tenantID:    run.exec.TenantID,
		executionID: run.exec.ID,
		workflowID:  run.exec.WorkflowID,
		nodes:       make(map[string]wftypes.NodeExecution),
		changed:     make(map[string]bool),
		wake:        make(chan struct{}, 1),
		stopped:     make(chan struct{}),
		finished:    make(chan struct{}),
	}
	safe.GoFunc("erp.workflow.run_progress.loop", p.loop)
	return p
}

func (s *Service) runUpdateInterval() time.Duration {
	if s.runs.updateInterval > 0 {
		return s.runs.updateInterval
	}
	return runUpdateInterval
}

func (s *Service) runProgressSaveInterval() time.Duration {
	if s.runs.progressSaveInterval > 0 {
		return s.runs.progressSaveInterval
	}
	return runProgressSaveInterval
}

// RunStarted lists every node of the plan as pending and announces the run at
// once, so a watcher can draw the whole run before its first node finishes.
func (p *runProgress) RunStarted(_ context.Context, _ wfexec.RunInfo, plan []string) {
	p.mu.Lock()
	p.order = append([]string(nil), plan...)
	for _, id := range plan {
		p.nodes[id] = wftypes.NodeExecution{NodeID: id, Status: wftypes.StatusPending}
		p.changed[id] = true
	}
	p.unsaved = true
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *runProgress) NodeStarted(_ context.Context, _ wfexec.RunInfo, nodeID string) {
	started := time.Now()
	p.set(wftypes.NodeExecution{NodeID: nodeID, Status: wftypes.StatusExecuting, StartedAt: &started})
}

func (p *runProgress) NodeFinished(_ context.Context, _ wfexec.RunInfo, node wftypes.NodeExecution) {
	p.set(copyNodeExecution(node))
}

func (p *runProgress) set(node wftypes.NodeExecution) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, planned := p.nodes[node.NodeID]; !planned {
		p.order = append(p.order, node.NodeID)
	}
	p.nodes[node.NodeID] = node
	p.changed[node.NodeID] = true
	p.unsaved = true
}

// loop pushes and stores what changed until stop is called.
func (p *runProgress) loop() {
	defer close(p.finished)
	ticker := time.NewTicker(p.svc.runUpdateInterval())
	defer ticker.Stop()
	nextSave := time.Now().Add(p.svc.runProgressSaveInterval())
	for {
		select {
		case <-p.stopped:
			return
		case <-p.wake:
		case <-ticker.C:
		}
		nextSave = p.flush(nextSave)
	}
}

// flush pushes what changed and, once nextSave has come, stores it; it
// returns when the next save is due.
func (p *runProgress) flush(nextSave time.Time) time.Time {
	p.contained(p.push)
	if time.Now().Before(nextSave) {
		return nextSave
	}
	var took time.Duration
	p.contained(func() { took = p.save() })
	return time.Now().Add(max(p.svc.runProgressSaveInterval(), took*runProgressSaveShare))
}

// contained runs one step of the progress report behind a recover. Progress
// is a courtesy to whoever watches: a feed or a store that panics must cost
// neither the run nor the other half of the report.
func (p *runProgress) contained(step func()) {
	defer func() {
		if r := recover(); r != nil {
			logging.LogPanic(p.ctx, "workflow.run.progress", r)
		}
	}()
	step()
}

// takeChanged returns the nodes that changed since it was last called, in
// plan order.
func (p *runProgress) takeChanged() []wftypes.NodeExecution {
	p.mu.Lock()
	defer p.mu.Unlock()
	var changed []wftypes.NodeExecution
	for _, id := range p.order {
		if p.changed[id] {
			changed = append(changed, p.nodes[id])
		}
	}
	clear(p.changed)
	return changed
}

// push sends the nodes that changed since the last push to the feed.
func (p *runProgress) push() {
	feed := p.svc.cfg.RunFeed
	changed := p.takeChanged()
	if feed == nil || len(changed) == 0 {
		return
	}
	feed.RunUpdated(RunUpdate{
		TenantID:       p.tenantID,
		ExecutionID:    p.executionID,
		WorkflowID:     p.workflowID,
		Status:         wftypes.StatusExecuting,
		NodeExecutions: changed,
	})
}

// save stores the state of every node when the store is behind, and returns
// how long that took. A write that failed is due again at the next save, so
// the store catches up even when no node changes in between (a step that
// takes minutes). A run that is no longer running (cancelled, or failed from
// outside) is left alone: its final write is the caller's.
func (p *runProgress) save() time.Duration {
	p.mu.Lock()
	if !p.unsaved {
		p.mu.Unlock()
		return 0
	}
	snapshot := p.snapshotLocked()
	p.unsaved = false
	p.mu.Unlock()

	started := time.Now()
	ctx, cancel := context.WithTimeout(p.ctx, runPersistTimeout)
	defer cancel()
	if _, err := p.svc.repo().SaveExecutionProgress(ctx, p.executionID, snapshot); err != nil {
		p.mu.Lock()
		p.unsaved = true
		p.mu.Unlock()
		logging.InfraEvent(p.ctx, slog.LevelWarn, "workflow.execution.progress_save_failed",
			logging.ErrorAttr(err),
			slog.String("execution_id", p.executionID),
			slog.String(logging.FieldFailureLocation, "workflow.run.progress"),
		)
	}
	return time.Since(started)
}

// stop ends the pushing and storing and waits for a write in flight, so the
// run's final record is never overwritten by an older snapshot. It is safe to
// call more than once.
func (p *runProgress) stop() {
	p.stopOnce.Do(func() { close(p.stopped) })
	<-p.finished
}

// announceRunEnd tells the workflow's watchers how a run ended, with the nodes
// they have not heard of yet. final is the run as it is stored, so the status
// a watcher is told is the one it finds when it reads the run on this message.
func (s *Service) announceRunEnd(final *wftypes.WorkflowExecution, changed []wftypes.NodeExecution) {
	if s.cfg.RunFeed == nil {
		return
	}
	// The record is stored; a feed that panics must not make the run look
	// like it failed.
	defer func() {
		if r := recover(); r != nil {
			logging.LogPanic(context.Background(), "workflow.run.announce", r)
		}
	}()
	s.cfg.RunFeed.RunUpdated(RunUpdate{
		TenantID:       final.TenantID,
		ExecutionID:    final.ID,
		WorkflowID:     final.WorkflowID,
		Status:         final.Status,
		Error:          final.Error,
		NodeExecutions: changed,
	})
}

// snapshotLocked returns the state of every node as last reported, in plan
// order. The caller holds mu.
func (p *runProgress) snapshotLocked() []wftypes.NodeExecution {
	nodes := make([]wftypes.NodeExecution, 0, len(p.order))
	for _, id := range p.order {
		nodes = append(nodes, p.nodes[id])
	}
	return nodes
}

// settle ends a run whose executor did not report back: the states only a
// running run has become what they mean now that it is over (see
// settleLiveNodes) and count as changed, so the run's last update tells its
// watchers too. It returns the state of every node, in plan order.
func (p *runProgress) settle() []wftypes.NodeExecution {
	p.mu.Lock()
	defer p.mu.Unlock()
	settled := settleLiveNodes(p.snapshotLocked())
	for i, id := range p.order {
		if settled[i].Status != p.nodes[id].Status {
			p.nodes[id] = settled[i]
			p.changed[id] = true
		}
	}
	return settled
}

// errorStepInterrupted is the error of a step that was running when its run
// ended without an outcome.
const errorStepInterrupted = "the run stopped while this step was running, so it is not known whether the step finished"

// settleLiveNodes turns the node states only a running run has into what they
// mean once the run is over: a step still "executing" was interrupted, and a
// step still "pending" was never reached. A run that ends on its own replaces
// its live states with final records; one whose process stopped mid-run, or
// that panicked, leaves them behind, and a reader must not see a step running
// in a run that has ended. It returns nodes itself when nothing is live.
func settleLiveNodes(nodes []wftypes.NodeExecution) []wftypes.NodeExecution {
	var settled []wftypes.NodeExecution
	for i, node := range nodes {
		switch node.Status {
		case wftypes.StatusExecuting:
			node.Status = wftypes.StatusError
			node.Error, node.ErrorCode = errorStepInterrupted, wftypes.NodeErrRunInterrupted
		case wftypes.StatusPending:
			node.Status = wftypes.StatusSkipped
			node.SkipReason = wftypes.SkipRunAborted
		default:
			continue
		}
		if settled == nil {
			settled = slices.Clone(nodes)
		}
		settled[i] = node
	}
	if settled == nil {
		return nodes
	}
	return settled
}

// copyNodeExecution returns node with its inputs, outputs and items copied.
func copyNodeExecution(node wftypes.NodeExecution) wftypes.NodeExecution {
	node.Inputs = copyJSONObject(node.Inputs)
	node.Outputs = copyJSONObject(node.Outputs)
	if node.Items != nil {
		items := make([]wftypes.ExecutionItem, len(node.Items))
		for i, item := range node.Items {
			item.JSON = copyJSONObject(item.JSON)
			item.Binary = copyJSONObject(item.Binary)
			items[i] = item
		}
		node.Items = items
	}
	return node
}

func copyJSONObject(object map[string]any) map[string]any {
	if object == nil {
		return nil
	}
	out := make(map[string]any, len(object))
	for key, value := range object {
		out[key] = copyJSONValue(value)
	}
	return out
}

// copyJSONValue copies the containers of a JSON value. Anything else (text,
// numbers, bytes, a Go value a node input was configured with) is immutable
// or not shared, and is kept as it is.
func copyJSONValue(value any) any {
	switch x := value.(type) {
	case map[string]any:
		return copyJSONObject(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = copyJSONValue(item)
		}
		return out
	default:
		return value
	}
}
