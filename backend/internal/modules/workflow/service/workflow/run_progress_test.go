package workflowsvc

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// engineExecutor runs graphs on the real executor, so the service's observer
// is driven by a real run.
type engineExecutor struct {
	stubGraphExecutor
	engine *wfexec.Executor
}

func (e engineExecutor) ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	return e.engine.ExecuteWithEnv(ctx, wf, env)
}

// stepLog is what the test steps of a run did.
type stepLog struct {
	mu    sync.Mutex
	calls map[string]int
	down  map[string]bool
	// inputs is what each step received last.
	inputs map[string]map[string]any
}

func newStepLog() *stepLog {
	return &stepLog{calls: map[string]int{}, down: map[string]bool{}, inputs: map[string]map[string]any{}}
}

func (l *stepLog) ran(id string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls[id]
}

func (l *stepLog) setDown(id string, down bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.down[id] = down
}

func (l *stepLog) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.calls)
}

// stepNode echoes its inputs. It counts its runs under metadata["step"], fails
// while that step is down and, with metadata["gate"], reports that it was
// entered and waits to be released.
type stepNode struct {
	log     *stepLog
	entered chan string
	release chan struct{}
}

func (n stepNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	id := nc.Metadata["step"]
	n.log.mu.Lock()
	n.log.calls[id]++
	n.log.inputs[id] = maps.Clone(nc.Inputs)
	down := n.log.down[id]
	n.log.mu.Unlock()
	if nc.Metadata["gate"] == "true" {
		n.entered <- id
		select {
		case <-n.release:
		case <-nc.Ctx.Done():
			return nodes.NodeResult{}, nc.Ctx.Err()
		}
	}
	if down {
		return nodes.NodeResult{Error: id + " is down: token=abcdef1234567890"}, nil
	}
	outputs := maps.Clone(nc.Inputs)
	if outputs == nil {
		outputs = map[string]any{}
	}
	outputs["by"] = id
	return nodes.NodeResult{Outputs: outputs}, nil
}

// pauseNode parks its run until the time is up.
type pauseNode struct{}

func (pauseNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Outputs: nodes.ParkUntil(time.Now())}, nil
}

// liveRun is a service over the real executor with a workflow of test steps.
type liveRun struct {
	svc     *Service
	repo    *memoryRepo
	feed    *recordingFeed
	log     *stepLog
	entered chan string
	release chan struct{}
}

func step(id string, metadata ...string) wftypes.Node {
	node := wftypes.Node{ID: id, Type: "step", Metadata: map[string]string{"step": id}}
	for i := 0; i+1 < len(metadata); i += 2 {
		node.Metadata[metadata[i]] = metadata[i+1]
	}
	return node
}

// chain links the steps one after the other.
func chain(steps ...wftypes.Node) ([]wftypes.Node, []wftypes.Edge) {
	edges := make([]wftypes.Edge, 0, len(steps))
	for i := 1; i < len(steps); i++ {
		edges = append(edges, wftypes.Edge{Source: steps[i-1].ID, Target: steps[i].ID})
	}
	return steps, edges
}

func newLiveRun(t *testing.T, nodeList []wftypes.Node, edges []wftypes.Edge) *liveRun {
	t.Helper()
	live := &liveRun{
		repo: newMemoryRepo(), log: newStepLog(),
		entered: make(chan string, 16), release: make(chan struct{}),
	}
	live.feed = &recordingFeed{repo: live.repo}
	reg := nodes.NewRegistry()
	if err := reg.Register(nodes.NodeType{ID: "step", Type: "step"}, func() nodes.ExecutableNode {
		return stepNode{log: live.log, entered: live.entered, release: live.release}
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(nodes.NodeType{ID: "receive-erp-event", Type: "receive-erp-event", Category: nodes.CategoryTrigger}, func() nodes.ExecutableNode {
		return stepNode{log: live.log}
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(nodes.NodeType{ID: "pause", Type: "pause"}, func() nodes.ExecutableNode { return pauseNode{} }); err != nil {
		t.Fatal(err)
	}
	live.repo.workflows["wf-1"] = &wftypes.Workflow{
		ID: "wf-1", Name: "Order follow-up", Enabled: true, CreatedBy: runOwner,
		TenantID: runTenant, CompanyID: runCompany, Nodes: nodeList, Edges: edges,
	}
	live.svc = New(Config{
		Repo: live.repo, Exec: engineExecutor{engine: wfexec.NewExecutor(reg, nil)}, TriggerVault: stubVault{},
		EnvForContext: func(context.Context) nodes.Env { return nodes.Env{} },
		RunFeed:       live.feed,
	})
	// A run of a few milliseconds must not be told and stored on every node.
	live.svc.runs.updateInterval = time.Hour
	live.svc.runs.progressSaveInterval = time.Hour
	return live
}

// recordingFeed keeps every update and event, and what the store said about
// the run when its last update arrived.
type recordingFeed struct {
	repo *memoryRepo

	mu           sync.Mutex
	updates      []RunUpdate
	events       []RunEvent
	storedAtEnd  map[string]string
	failRunEnded error
}

func (f *recordingFeed) RunUpdated(update RunUpdate) {
	stored := ""
	if update.Status != wftypes.StatusExecuting {
		stored = f.repo.stored(update.ExecutionID).Status
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, update)
	if stored != "" {
		if f.storedAtEnd == nil {
			f.storedAtEnd = map[string]string{}
		}
		f.storedAtEnd[update.ExecutionID] = stored
	}
}

func (f *recordingFeed) RunEnded(_ context.Context, event RunEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
	return f.failRunEnded
}

// of returns the updates of one execution.
func (f *recordingFeed) of(executionID string) []RunUpdate {
	f.mu.Lock()
	defer f.mu.Unlock()
	var updates []RunUpdate
	for _, update := range f.updates {
		if update.ExecutionID == executionID {
			updates = append(updates, update)
		}
	}
	return updates
}

func (f *recordingFeed) eventsOf(executionID string) []RunEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []RunEvent
	for _, event := range f.events {
		if event.ExecutionID == executionID {
			found = append(found, event)
		}
	}
	return found
}

// merged is the state a watcher holds after merging updates by node id.
func merged(updates []RunUpdate) map[string]string {
	state := map[string]string{}
	for _, update := range updates {
		for _, node := range update.NodeExecutions {
			state[node.NodeID] = node.Status
		}
	}
	return state
}

func statuses(nodeExecutions []wftypes.NodeExecution) map[string]string {
	state := make(map[string]string, len(nodeExecutions))
	for _, node := range nodeExecutions {
		state[node.NodeID] = node.Status
	}
	return state
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// A run can be watched while it happens. Its watchers are told the plan when
// it starts and every change of a node after that, and the store holds the
// state of every node while the run is still executing, so a reader that
// arrives mid-run sees which step is running. Before, nothing was stored or
// sent until the run had ended.
func TestRunIsStoredAndAnnouncedStepByStep(t *testing.T) {
	live := newLiveRun(t, nil, nil)
	nodeList, edges := chain(step("first"), step("held", "gate", "true"), step("last"))
	wf := live.repo.workflows["wf-1"]
	wf.Nodes, wf.Edges = nodeList, edges
	live.svc.runs.updateInterval = 2 * time.Millisecond
	live.svc.runs.progressSaveInterval = 5 * time.Millisecond

	exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if id := <-live.entered; id != "held" {
		t.Fatalf("entered %q", id)
	}
	midRun := map[string]string{
		"first": wftypes.StatusCompleted, "held": wftypes.StatusExecuting, "last": wftypes.StatusPending,
	}
	eventually(t, "the watchers to hear of the running step", func() bool {
		return reflect.DeepEqual(merged(live.feed.of(exec.ID)), midRun)
	})
	eventually(t, "the store to hold the running step", func() bool {
		return reflect.DeepEqual(statuses(live.repo.stored(exec.ID).NodeExecutions), midRun)
	})
	stored := live.repo.stored(exec.ID)
	if stored.Status != wftypes.StatusExecuting {
		t.Fatalf("stored status mid-run = %s", stored.Status)
	}
	var held wftypes.NodeExecution
	for _, node := range stored.NodeExecutions {
		if node.NodeID == "held" {
			held = node
		}
	}
	if held.StartedAt == nil || held.EndedAt != nil {
		t.Fatalf("the running step must have started and not ended: %+v", held)
	}
	first := live.feed.of(exec.ID)[0]
	if first.Status != wftypes.StatusExecuting || first.WorkflowID != "wf-1" || first.TenantID != runTenant {
		t.Fatalf("first update = %+v", first)
	}
	var planned []string
	for _, node := range first.NodeExecutions {
		planned = append(planned, node.NodeID)
	}
	if !reflect.DeepEqual(planned, []string{"first", "held", "last"}) {
		t.Fatalf("the first update must list the whole plan in order, got %v", planned)
	}

	close(live.release)
	waitForRuns(t, live.svc)

	allDone := map[string]string{
		"first": wftypes.StatusCompleted, "held": wftypes.StatusCompleted, "last": wftypes.StatusCompleted,
	}
	updates := live.feed.of(exec.ID)
	last := updates[len(updates)-1]
	if last.Status != wftypes.StatusCompleted || !reflect.DeepEqual(merged(updates), allDone) {
		t.Fatalf("last update = %s, merged = %v", last.Status, merged(updates))
	}
	for _, update := range updates[:len(updates)-1] {
		if update.Status != wftypes.StatusExecuting {
			t.Fatalf("an update before the last one has status %s", update.Status)
		}
	}
	// A watcher that reads the run on its last update gets the final record.
	if got := live.feed.storedAtEnd[exec.ID]; got != wftypes.StatusCompleted {
		t.Fatalf("the store said %q when the end was announced", got)
	}
	final := live.repo.stored(exec.ID)
	if final.Status != wftypes.StatusCompleted || !reflect.DeepEqual(statuses(final.NodeExecutions), allDone) {
		t.Fatalf("final record = %s %v", final.Status, statuses(final.NodeExecutions))
	}
	if live.repo.progressSaves == 0 {
		t.Fatal("the run was never stored while it executed")
	}
}

// Progress costs a run of many quick nodes almost nothing: its changes travel
// in a couple of messages and it is stored once, when it ends, instead of
// once or twice per node.
func TestQuickRunIsNotStoredOrAnnouncedPerNode(t *testing.T) {
	steps := make([]wftypes.Node, 0, 200)
	for i := range 200 {
		steps = append(steps, step(fmt.Sprintf("n%03d", i)))
	}
	nodeList, edges := chain(steps...)
	live := newLiveRun(t, nodeList, edges)

	exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)

	if live.repo.progressSaves != 0 {
		t.Fatalf("a run of milliseconds was stored %d times before it ended", live.repo.progressSaves)
	}
	updates := live.feed.of(exec.ID)
	if len(updates) == 0 || len(updates) > 2 {
		t.Fatalf("200 nodes were announced in %d messages, want at most 2", len(updates))
	}
	state := merged(updates)
	if len(state) != 200 {
		t.Fatalf("the watchers heard of %d nodes, want 200", len(state))
	}
	for id, status := range state {
		if status != wftypes.StatusCompleted {
			t.Fatalf("%s = %s", id, status)
		}
	}
	if final := live.repo.stored(exec.ID); final.Status != wftypes.StatusCompleted || len(final.NodeExecutions) != 200 {
		t.Fatalf("final record = %s with %d nodes", final.Status, len(final.NodeExecutions))
	}
}

// Whatever starts a run, it is watched: its end is announced to the workflow's
// watchers and raises the run's domain event exactly once.
func TestEveryRunSourceIsWatched(t *testing.T) {
	queue := func(live *liveRun, ctx context.Context) (string, error) {
		trigger := *saleCreated()
		origin := events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 1}
		if err := live.svc.QueueERPTrigger(ctx, "wf-1", trigger, origin, "sale.created:s-1"); err != nil {
			return "", err
		}
		row, err := live.repo.ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns)
		if err != nil || row == nil {
			return "", fmt.Errorf("claim = %v, %v", row, err)
		}
		return row.ID, live.svc.runQueuedERPTrigger(context.Background(), row)
	}
	id := func(exec *wftypes.WorkflowExecution, err error) (string, error) {
		if err != nil {
			return "", err
		}
		return exec.ID, nil
	}
	sources := map[string]func(*liveRun) (string, error){
		"manual": func(live *liveRun) (string, error) { return id(live.svc.ExecuteAsync(userCtx(), "wf-1", nil)) },
		"test":   func(live *liveRun) (string, error) { return id(live.svc.ExecuteTestAsync(userCtx(), "wf-1", nil)) },
		"schedule": func(live *liveRun) (string, error) {
			return id(live.svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{CronTrigger: &nodes.CronTriggerData{Expression: "0 9 * * *"}}))
		},
		"webhook": func(live *liveRun) (string, error) {
			return id(live.svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}}))
		},
		"event queue": func(live *liveRun) (string, error) { return queue(live, systemCtx()) },
		"retry": func(live *liveRun) (string, error) {
			live.log.setDown("only", true)
			failed, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
			if err != nil {
				return "", err
			}
			waitForRuns(t, live.svc)
			live.log.setDown("only", false)
			return id(live.svc.RetryExecution(userCtx(), failed.ID, wftypes.RetryExecutionRequest{}))
		},
	}
	for name, start := range sources {
		t.Run(name, func(t *testing.T) {
			nodeList, edges := chain(wftypes.Node{ID: "t", Type: "receive-erp-event"}, step("only"))
			live := newLiveRun(t, nodeList, edges)
			executionID, err := start(live)
			if err != nil {
				t.Fatal(err)
			}
			waitForRuns(t, live.svc)

			updates := live.feed.of(executionID)
			if len(updates) == 0 {
				t.Fatal("the run was never announced")
			}
			last := updates[len(updates)-1]
			want := map[string]string{"t": wftypes.StatusCompleted, "only": wftypes.StatusCompleted}
			if last.Status != wftypes.StatusCompleted || !reflect.DeepEqual(merged(updates), want) {
				t.Fatalf("last update = %s, merged = %v", last.Status, merged(updates))
			}
			raised := live.feed.eventsOf(executionID)
			if len(raised) != 1 || raised[0].Type != RunCompletedEvent {
				t.Fatalf("events = %+v, want one %s", raised, RunCompletedEvent)
			}
		})
	}
}

// A finished run raises workflow.run.completed or workflow.run.failed once,
// after its record is stored, naming the run and, when it failed, the step and
// the reason with credentials masked. The manifest declared both events and
// nothing ever raised them.
func TestRunEvents(t *testing.T) {
	nodeList, edges := chain(wftypes.Node{ID: "t", Type: "receive-erp-event"}, step("mail"), step("after"))
	live := newLiveRun(t, nodeList, edges)

	done, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	completed := live.feed.eventsOf(done.ID)
	if len(completed) != 1 {
		t.Fatalf("events = %+v", completed)
	}
	event := completed[0]
	if event.Type != RunCompletedEvent || event.TenantID != runTenant || event.CompanyID != runCompany || event.ExecutionID != done.ID {
		t.Fatalf("event = %+v", event)
	}
	payload := event.Payload
	if payload["execution_id"] != done.ID || payload["workflow_id"] != "wf-1" || payload["workflow_name"] != "Order follow-up" ||
		payload["status"] != wftypes.StatusCompleted || payload["mode"] != wftypes.ExecutionModeManual {
		t.Fatalf("payload = %#v", payload)
	}
	for _, key := range []string{"started_at", "ended_at", "duration_ms"} {
		if _, present := payload[key]; !present {
			t.Fatalf("payload lacks %s: %#v", key, payload)
		}
	}
	for _, key := range []string{"error", "error_code", "failed_node_id", "retry_of"} {
		if _, present := payload[key]; present {
			t.Fatalf("a completed first run has no %s: %#v", key, payload)
		}
	}

	live.log.setDown("mail", true)
	broken, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	failed := live.feed.eventsOf(broken.ID)
	if len(failed) != 1 || failed[0].Type != RunFailedEvent {
		t.Fatalf("events = %+v", failed)
	}
	payload = failed[0].Payload
	if payload["status"] != wftypes.StatusError || payload["failed_node_id"] != "mail" || payload["error_code"] != wftypes.NodeErrFailed {
		t.Fatalf("payload = %#v", payload)
	}
	if text, _ := payload["error"].(string); !strings.HasPrefix(text, "mail is down") || strings.Contains(text, "abcdef1234567890") {
		t.Fatalf("error = %q, want the reason with the token masked", text)
	}

	live.log.setDown("mail", false)
	retry, err := live.svc.RetryExecution(userCtx(), broken.ID, wftypes.RetryExecutionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	if raised := live.feed.eventsOf(retry.ID); len(raised) != 1 || raised[0].Payload["retry_of"] != broken.ID || raised[0].Payload["mode"] != wftypes.ExecutionModeRetry {
		t.Fatalf("retry events = %+v", raised)
	}
}

// A run that was stopped on purpose, or that will run again under the same
// id, raises no event: cancelled is neither completed nor failed, and a run
// interrupted by shutdown gives its key back so its trigger is delivered again.
func TestRunsWithoutAnOutcomeRaiseNoEvent(t *testing.T) {
	nodeList, edges := chain(step("held", "gate", "true"))
	t.Run("cancelled", func(t *testing.T) {
		live := newLiveRun(t, nodeList, edges)
		exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
		if err != nil {
			t.Fatal(err)
		}
		<-live.entered
		cancel, _ := live.svc.cfg.Cancels.Load(exec.ID)
		if !live.repo.cancelExecution(exec.ID) {
			t.Fatal("the run was not running when cancelled")
		}
		cancel.(context.CancelFunc)()
		waitForRuns(t, live.svc)
		if raised := live.feed.eventsOf(exec.ID); len(raised) != 0 {
			t.Fatalf("a cancelled run raised %+v", raised)
		}
		updates := live.feed.of(exec.ID)
		if last := updates[len(updates)-1]; last.Status != wftypes.StatusCancelled {
			t.Fatalf("the watchers were told %s", last.Status)
		}
	})
	t.Run("interrupted with its key released", func(t *testing.T) {
		live := newLiveRun(t, nodeList, edges)
		exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", map[string]any{idempotencyParam: "order-7"})
		if err != nil {
			t.Fatal(err)
		}
		<-live.entered
		live.svc.InterruptRuns()
		waitForRuns(t, live.svc)
		if stored := live.repo.stored(exec.ID); stored.Error != wftypes.ErrorRunInterrupted || stored.DeduplicationKey != "" {
			t.Fatalf("stored = %s %q key=%q", stored.Status, stored.Error, stored.DeduplicationKey)
		}
		if raised := live.feed.eventsOf(exec.ID); len(raised) != 0 {
			t.Fatalf("a run that will be redelivered raised %+v", raised)
		}
	})
	t.Run("interrupted without a key", func(t *testing.T) {
		live := newLiveRun(t, nodeList, edges)
		exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
		if err != nil {
			t.Fatal(err)
		}
		<-live.entered
		live.svc.InterruptRuns()
		waitForRuns(t, live.svc)
		// Nothing will run this execution again: its failure is final.
		if raised := live.feed.eventsOf(exec.ID); len(raised) != 1 || raised[0].Type != RunFailedEvent {
			t.Fatalf("events = %+v", raised)
		}
	})
}

// A feed that cannot publish the event does not fail the run.
func TestRunEventFailureDoesNotFailTheRun(t *testing.T) {
	nodeList, edges := chain(step("only"))
	live := newLiveRun(t, nodeList, edges)
	live.feed.failRunEnded = apperr.ServiceUnavailable("outbox is down")
	exec, err := live.svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{CronTrigger: &nodes.CronTriggerData{Expression: "0 9 * * *"}})
	if err != nil || exec.Status != wftypes.StatusCompleted {
		t.Fatalf("run = %+v, %v", exec, err)
	}
}

// A run without a feed is still stored step by step.
func TestRunWithoutAFeedIsStillStoredStepByStep(t *testing.T) {
	nodeList, edges := chain(step("first"), step("held", "gate", "true"))
	live := newLiveRun(t, nodeList, edges)
	live.svc.cfg.RunFeed = nil
	live.svc.runs.progressSaveInterval = 2 * time.Millisecond
	live.svc.runs.updateInterval = 2 * time.Millisecond
	exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-live.entered
	eventually(t, "the store to hold the running step", func() bool {
		return statuses(live.repo.stored(exec.ID).NodeExecutions)["held"] == wftypes.StatusExecuting
	})
	close(live.release)
	waitForRuns(t, live.svc)
	if final := live.repo.stored(exec.ID); final.Status != wftypes.StatusCompleted {
		t.Fatalf("final = %s (%s)", final.Status, final.Error)
	}
}

// A snapshot stored while the run executes never replaces the run's final
// record, and a cancelled run is not written over by its own progress.
func TestProgressNeverOverwritesTheOutcome(t *testing.T) {
	repo := newMemoryRepo()
	done := wftypes.WorkflowExecution{ID: "e-done", Status: wftypes.StatusCompleted, NodeExecutions: []wftypes.NodeExecution{{NodeID: "n", Status: wftypes.StatusCompleted}}}
	repo.executions[done.ID] = &done
	saved, err := repo.SaveExecutionProgress(context.Background(), done.ID, []wftypes.NodeExecution{{NodeID: "n", Status: wftypes.StatusExecuting}})
	if err != nil || saved || repo.stored(done.ID).NodeExecutions[0].Status != wftypes.StatusCompleted {
		t.Fatalf("saved=%v err=%v record=%+v", saved, err, repo.stored(done.ID).NodeExecutions)
	}
}

// The copy a node record is watched and stored through shares nothing a later
// node could still change.
func TestCopyNodeExecutionIsIndependent(t *testing.T) {
	inner := map[string]any{"id": "a"}
	list := []any{inner}
	original := wftypes.NodeExecution{
		NodeID:  "n",
		Inputs:  map[string]any{"rows": list},
		Outputs: map[string]any{"row": inner},
		Items:   []wftypes.ExecutionItem{{JSON: map[string]any{"row": inner}}},
	}
	copied := copyNodeExecution(original)
	inner["id"] = "changed"
	list[0] = "replaced"
	want := map[string]any{"id": "a"}
	if !reflect.DeepEqual(copied.Inputs["rows"], []any{want}) || !reflect.DeepEqual(copied.Outputs["row"], want) ||
		!reflect.DeepEqual(copied.Items[0].JSON["row"], want) {
		t.Fatalf("the copy changed with the original: %+v", copied)
	}
}

// A run whose server stopped mid-run is failed from outside (the stale-run
// reaper), and nothing replaces the live states its last snapshot stored. Read
// back, the step that was running is reported as interrupted and the steps
// never reached as skipped: a run that is over must not show a step running.
// While the run is still executing the live states are returned as they are.
func TestGetExecution_SettlesLiveNodeStatesOfARunThatIsOver(t *testing.T) {
	started := time.Now().Add(-time.Hour)
	snapshot := func() []wftypes.NodeExecution {
		return []wftypes.NodeExecution{
			{NodeID: "first", Status: wftypes.StatusCompleted, Outputs: map[string]any{"ok": true}},
			{NodeID: "held", Status: wftypes.StatusExecuting, StartedAt: &started},
			{NodeID: "last", Status: wftypes.StatusPending},
		}
	}
	svc, repo := newRunService(&scriptedExecutor{})
	for id, status := range map[string]string{"e-running": wftypes.StatusExecuting, "e-dead": wftypes.StatusError, "e-cancelled": wftypes.StatusCancelled} {
		repo.executions[id] = &wftypes.WorkflowExecution{
			ID: id, WorkflowID: "wf-1", Status: status, NodeExecutions: snapshot(), TenantID: runTenant, CompanyID: runCompany,
		}
	}

	running, err := svc.GetExecution(userCtx(), "e-running")
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(running.NodeExecutions); got["held"] != wftypes.StatusExecuting || got["last"] != wftypes.StatusPending {
		t.Fatalf("a running run must keep its live states: %v", got)
	}

	for _, id := range []string{"e-dead", "e-cancelled"} {
		over, err := svc.GetExecution(userCtx(), id)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]wftypes.NodeExecution{}
		for _, node := range over.NodeExecutions {
			byID[node.NodeID] = node
		}
		held := byID["held"]
		if held.Status != wftypes.StatusError || held.ErrorCode != wftypes.NodeErrRunInterrupted || held.Error == "" || held.StartedAt == nil {
			t.Fatalf("%s: the step that was running = %+v", id, held)
		}
		if last := byID["last"]; last.Status != wftypes.StatusSkipped || last.SkipReason != wftypes.SkipRunAborted {
			t.Fatalf("%s: the step never reached = %+v", id, last)
		}
		if first := byID["first"]; first.Status != wftypes.StatusCompleted || first.Outputs["ok"] != true {
			t.Fatalf("%s: a finished step changed: %+v", id, first)
		}
		// What is stored is not rewritten by a read.
		if stored := statuses(repo.stored(id).NodeExecutions); stored["held"] != wftypes.StatusExecuting {
			t.Fatalf("%s: the read changed the stored record: %v", id, stored)
		}
	}
}

// panickingEngine runs the graph on the real executor and then panics, the
// way a bug outside the nodes would.
type panickingEngine struct{ engineExecutor }

func (e panickingEngine) ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	if _, err := e.engineExecutor.ExecuteWithEnv(ctx, wf, env); err != nil {
		return nil, err
	}
	panic("executor bug")
}

// A run whose executor panics is recorded as failed with the steps it was
// seen to complete, not with an empty record.
func TestPanickedRunKeepsTheStepsItWasSeenToDo(t *testing.T) {
	nodeList, edges := chain(step("first"), step("second"))
	live := newLiveRun(t, nodeList, edges)
	live.svc.cfg.Exec = panickingEngine{live.svc.cfg.Exec.(engineExecutor)}

	exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)
	stored := live.repo.stored(exec.ID)
	if stored.Status != wftypes.StatusError || !strings.Contains(stored.Error, "run panicked") {
		t.Fatalf("stored = %s %q", stored.Status, stored.Error)
	}
	want := map[string]string{"first": wftypes.StatusCompleted, "second": wftypes.StatusCompleted}
	if got := statuses(stored.NodeExecutions); !reflect.DeepEqual(got, want) {
		t.Fatalf("node records = %v, want %v", got, want)
	}
	if raised := live.feed.eventsOf(exec.ID); len(raised) != 1 || raised[0].Type != RunFailedEvent {
		t.Fatalf("events = %+v", raised)
	}
}

func TestSettleLiveNodes(t *testing.T) {
	final := []wftypes.NodeExecution{{NodeID: "a", Status: wftypes.StatusCompleted}, {NodeID: "b", Status: wftypes.StatusSkipped}}
	if got := settleLiveNodes(final); &got[0] != &final[0] {
		t.Fatal("a record without live states must be returned as it is")
	}
	live := []wftypes.NodeExecution{{NodeID: "a", Status: wftypes.StatusExecuting}, {NodeID: "b", Status: wftypes.StatusPending}}
	settled := settleLiveNodes(live)
	if live[0].Status != wftypes.StatusExecuting || live[1].Status != wftypes.StatusPending {
		t.Fatal("the input was modified")
	}
	if settled[0].Status != wftypes.StatusError || settled[0].ErrorCode != wftypes.NodeErrRunInterrupted ||
		settled[1].Status != wftypes.StatusSkipped || settled[1].SkipReason != wftypes.SkipRunAborted {
		t.Fatalf("settled = %+v", settled)
	}
}

// A queued event whose workflow can no longer run (it was disabled after the
// event was delivered) fails without ever executing. Nobody waits on such a
// run, so it too is announced and raises workflow.run.failed.
func TestQueuedRunThatCannotStartIsAnnounced(t *testing.T) {
	nodeList, edges := chain(wftypes.Node{ID: "t", Type: "receive-erp-event"}, step("only"))
	live := newLiveRun(t, nodeList, edges)
	ctx := systemCtx()
	origin := events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 1}
	if err := live.svc.QueueERPTrigger(ctx, "wf-1", *saleCreated(), origin, "sale.created:s-1"); err != nil {
		t.Fatal(err)
	}
	live.repo.workflows["wf-1"].Enabled = false
	row, err := live.repo.ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns)
	if err != nil || row == nil {
		t.Fatalf("claim = %v, %v", row, err)
	}
	if err := live.svc.runQueuedERPTrigger(ctx, row); err == nil {
		t.Fatal("a disabled workflow must fail its queued run")
	}
	if live.log.ran("only") != 0 {
		t.Fatal("the run executed")
	}
	updates := live.feed.of(row.ID)
	if len(updates) != 1 || updates[0].Status != wftypes.StatusError || updates[0].Error != "workflow is disabled" || updates[0].WorkflowID != "wf-1" {
		t.Fatalf("updates = %+v", updates)
	}
	if raised := live.feed.eventsOf(row.ID); len(raised) != 1 || raised[0].Type != RunFailedEvent || raised[0].Payload["error"] != "workflow is disabled" {
		t.Fatalf("events = %+v", raised)
	}
}

// panickingFeed fails the way a bug in a watcher would.
type panickingFeed struct{}

func (panickingFeed) RunUpdated(RunUpdate)                     { panic("feed bug") }
func (panickingFeed) RunEnded(context.Context, RunEvent) error { panic("feed bug") }

// Progress is a courtesy to whoever watches. A feed that panics takes neither
// the server nor the run with it: the run completes and is stored as it went.
// Nor does it cost the store its step-by-step write: the pass that pushes and
// stores (here the only one, when the run starts) used to end at the panic.
func TestPanickingFeedDoesNotBreakTheRun(t *testing.T) {
	nodeList, edges := chain(step("first"), step("held", "gate", "true"), step("last"))
	live := newLiveRun(t, nodeList, edges)
	live.svc.cfg.RunFeed = panickingFeed{}
	live.svc.runs.progressSaveInterval = time.Nanosecond
	exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-live.entered
	eventually(t, "the store to hold the run's steps", func() bool {
		return len(live.repo.stored(exec.ID).NodeExecutions) == 3
	})
	close(live.release)
	waitForRuns(t, live.svc)
	stored := live.repo.stored(exec.ID)
	want := map[string]string{"first": wftypes.StatusCompleted, "held": wftypes.StatusCompleted, "last": wftypes.StatusCompleted}
	if stored.Status != wftypes.StatusCompleted || !reflect.DeepEqual(statuses(stored.NodeExecutions), want) {
		t.Fatalf("stored = %s (%s) %v", stored.Status, stored.Error, statuses(stored.NodeExecutions))
	}
}
