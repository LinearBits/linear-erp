package workflowsvc

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// faultyStore is the memory store with writes that fail on demand.
type faultyStore struct {
	*memoryRepo
	// finalWrite, when set, is the error of every final write.
	finalWrite error
	// progressDown makes the step-by-step writes fail; progressFailures
	// counts the ones that did.
	progressDown     atomic.Bool
	progressFailures atomic.Int32
}

func (s *faultyStore) UpdateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	if s.finalWrite != nil {
		return s.finalWrite
	}
	return s.memoryRepo.UpdateExecution(ctx, e)
}

func (s *faultyStore) SaveExecutionProgress(ctx context.Context, execID string, nodeExecutions []wftypes.NodeExecution) (bool, error) {
	if s.progressDown.Load() {
		s.progressFailures.Add(1)
		return false, errors.New("connection reset")
	}
	return s.memoryRepo.SaveExecutionProgress(ctx, execID, nodeExecutions)
}

// failStaleRun does to a running row what the stale-run reaper does: failed,
// with its idempotency key released.
func (m *memoryRepo) failStaleRun(execID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.executions[execID]
	now := time.Now()
	e.Status, e.Error, e.DeduplicationKey, e.EndedAt = wftypes.StatusError, wftypes.ErrorRunOverran, "", &now
}

// The final write keeps the outcome of a run that was finished from outside
// while it went on executing (cancelled through another replica, whose cancel
// this process only notices at its next heartbeat; failed by the stale-run
// reaper). The watchers and the event bus were told the executor's status
// instead: "completed", and workflow.run.completed, for a run whose record
// says cancelled. Both now speak from the record.
func TestRunEndIsAnnouncedAsItIsStored(t *testing.T) {
	nodeList, edges := chain(step("held", "gate", "true"))
	finishFromOutside := func(t *testing.T, params map[string]any, finish func(*liveRun, string)) (*liveRun, string) {
		t.Helper()
		live := newLiveRun(t, nodeList, edges)
		exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", params)
		if err != nil {
			t.Fatal(err)
		}
		<-live.entered
		finish(live, exec.ID)
		// The step never hears of it and completes.
		close(live.release)
		waitForRuns(t, live.svc)
		return live, exec.ID
	}
	lastUpdate := func(live *liveRun, id string) RunUpdate {
		updates := live.feed.of(id)
		return updates[len(updates)-1]
	}

	t.Run("cancelled elsewhere", func(t *testing.T) {
		live, id := finishFromOutside(t, nil, func(live *liveRun, id string) {
			if !live.repo.cancelExecution(id) {
				t.Fatal("the run was not running when cancelled")
			}
		})
		stored := live.repo.stored(id)
		if stored.Status != wftypes.StatusCancelled || statuses(stored.NodeExecutions)["held"] != wftypes.StatusCompleted {
			t.Fatalf("stored = %s %v, want cancelled with the step's result kept", stored.Status, statuses(stored.NodeExecutions))
		}
		if last := lastUpdate(live, id); last.Status != wftypes.StatusCancelled {
			t.Fatalf("the watchers were told %q for a run stored as cancelled", last.Status)
		}
		if raised := live.feed.eventsOf(id); len(raised) != 0 {
			t.Fatalf("a cancelled run raised %+v", raised)
		}
	})

	t.Run("failed by the reaper, key released", func(t *testing.T) {
		live, id := finishFromOutside(t, map[string]any{idempotencyParam: "order-7"}, func(live *liveRun, id string) {
			live.repo.failStaleRun(id)
		})
		if last := lastUpdate(live, id); last.Status != wftypes.StatusError || last.Error != wftypes.ErrorRunOverran {
			t.Fatalf("the watchers were told %q (%q)", last.Status, last.Error)
		}
		// The trigger will be delivered again and run under the same id.
		if raised := live.feed.eventsOf(id); len(raised) != 0 {
			t.Fatalf("a run whose key was released raised %+v", raised)
		}
	})

	t.Run("failed by the reaper, no key", func(t *testing.T) {
		live, id := finishFromOutside(t, nil, func(live *liveRun, id string) { live.repo.failStaleRun(id) })
		raised := live.feed.eventsOf(id)
		if len(raised) != 1 || raised[0].Type != RunFailedEvent || raised[0].Payload["error"] != wftypes.ErrorRunOverran {
			t.Fatalf("events = %+v, want one %s with the stored error", raised, RunFailedEvent)
		}
	})

	t.Run("the caller that waited is answered from the record", func(t *testing.T) {
		live := newLiveRun(t, nodeList, edges)
		go func() {
			<-live.entered
			live.repo.cancelExecution(live.repo.onlyExecution().ID)
			close(live.release)
		}()
		exec, err := live.svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{CronTrigger: &nodes.CronTriggerData{Expression: "0 9 * * *"}})
		if err != nil || exec.Status != wftypes.StatusCancelled {
			t.Fatalf("answer = %+v, %v", exec, err)
		}
	})
}

// The caller that waited for a run is handed what its steps produced beside
// the record: an HTTP trigger answers with the result of the workflow's reply
// step. When the record was all a run handed back, that answer carried the
// record's masks. The record, which is what is stored and what a later read
// returns, keeps them.
func TestWaitingCallerIsHandedWhatTheStepsProduced(t *testing.T) {
	const token = "partner-verify-token-2026"
	vault := step("vault")
	vault.Inputs = []wftypes.Parameter{{Name: "value", Value: token}}
	vault.Outputs = []wftypes.Parameter{{Name: "value", Type: "secret"}}
	live := newLiveRun(t, []wftypes.Node{vault, step("reply")}, []wftypes.Edge{
		{Source: "vault", Target: "reply", SourceOutput: "value", TargetInput: "body"},
	})
	replyOf := func(run *wftypes.WorkflowExecution) wftypes.NodeExecution {
		t.Helper()
		for _, node := range run.NodeExecutions {
			if node.NodeID == "reply" {
				return node
			}
		}
		t.Fatalf("the run has no record of the reply step: %+v", run.NodeExecutions)
		return wftypes.NodeExecution{}
	}

	exec, err := live.svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}})
	if err != nil || exec.Status != wftypes.StatusCompleted {
		t.Fatalf("run = %+v, %v", exec, err)
	}
	if got := exec.Result(replyOf(exec))["body"]; got != token {
		t.Fatalf("the caller was handed %v as the reply step's result, want what the step produced", got)
	}
	if shown := replyOf(exec).Outputs["body"]; shown != redact.Placeholder {
		t.Fatalf("the record handed back shows %v", shown)
	}
	if kept := replyOf(live.repo.stored(exec.ID)).Outputs["body"]; kept != redact.Placeholder {
		t.Fatalf("the stored record shows %v", kept)
	}
	read, err := live.svc.GetExecution(userCtx(), exec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := read.Result(replyOf(read))["body"]; got != redact.Placeholder {
		t.Fatalf("a run read back answers with %v, want what its record shows", got)
	}
}

// A run whose outcome could not be stored is not announced as ended and
// raises no event: the record still says it is executing, and whoever reads
// it on such a message would be told otherwise. The stale-run reaper settles
// it.
func TestRunWhoseOutcomeIsNotStoredIsNotAnnounced(t *testing.T) {
	nodeList, edges := chain(step("only"))
	live := newLiveRun(t, nodeList, edges)
	store := &faultyStore{memoryRepo: live.repo, finalWrite: errors.New("connection reset")}
	live.svc.cfg.Repo = store

	_, err := live.svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{CronTrigger: &nodes.CronTriggerData{Expression: "0 9 * * *"}})
	if err == nil {
		t.Fatal("the caller must hear that the outcome was not recorded")
	}
	id := live.repo.onlyExecution().ID
	if stored := live.repo.stored(id); stored.Status != wftypes.StatusExecuting {
		t.Fatalf("stored status = %s", stored.Status)
	}
	for _, update := range live.feed.of(id) {
		if update.Status != wftypes.StatusExecuting {
			t.Fatalf("the watchers were told %q although the record says executing", update.Status)
		}
	}
	if raised := live.feed.eventsOf(id); len(raised) != 0 {
		t.Fatalf("events = %+v", raised)
	}
}

// A progress write that fails is made again at the next save. It used to be
// forgotten until some node changed state, so during a step that takes
// minutes the store kept showing the state from before the failure.
func TestFailedProgressWriteIsRetried(t *testing.T) {
	nodeList, edges := chain(step("first"), step("held", "gate", "true"))
	live := newLiveRun(t, nodeList, edges)
	store := &faultyStore{memoryRepo: live.repo}
	store.progressDown.Store(true)
	live.svc.cfg.Repo = store
	live.svc.runs.updateInterval = 2 * time.Millisecond
	live.svc.runs.progressSaveInterval = 2 * time.Millisecond

	exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-live.entered
	// No node changes from here on. Let a write that has the running step fail.
	failedBefore := store.progressFailures.Load()
	eventually(t, "a progress write to fail", func() bool { return store.progressFailures.Load() > failedBefore })
	store.progressDown.Store(false)
	eventually(t, "the store to catch up with the running step", func() bool {
		return statuses(live.repo.stored(exec.ID).NodeExecutions)["held"] == wftypes.StatusExecuting
	})
	close(live.release)
	waitForRuns(t, live.svc)
}

// midRunPanicEngine starts the graph on the real executor and panics while a
// step is still running, the way a bug outside the nodes would.
type midRunPanicEngine struct {
	engineExecutor
	entered <-chan string
}

func (e midRunPanicEngine) ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	go func() { _, _ = e.engineExecutor.ExecuteWithEnv(ctx, wf, env) }()
	<-e.entered
	panic("executor bug")
}

// A run that dies with a step still running tells its watchers what its
// record says: that step was interrupted and the ones after it never ran.
// The record was settled, but the last update carried only the steps not
// pushed yet, so a watcher kept showing the step as running.
func TestPanickedRunSettlesItsLiveStepsForTheWatchers(t *testing.T) {
	nodeList, edges := chain(step("first"), step("held", "gate", "true"), step("last"))
	live := newLiveRun(t, nodeList, edges)
	live.svc.cfg.Exec = midRunPanicEngine{engineExecutor: live.svc.cfg.Exec.(engineExecutor), entered: live.entered}
	live.svc.runs.updateInterval = time.Millisecond
	t.Cleanup(func() { close(live.release) })

	exec, err := live.svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, live.svc)

	want := map[string]string{"first": wftypes.StatusCompleted, "held": wftypes.StatusError, "last": wftypes.StatusSkipped}
	stored := live.repo.stored(exec.ID)
	if stored.Status != wftypes.StatusError || !reflect.DeepEqual(statuses(stored.NodeExecutions), want) {
		t.Fatalf("stored = %s %v, want %v", stored.Status, statuses(stored.NodeExecutions), want)
	}
	updates := live.feed.of(exec.ID)
	if last := updates[len(updates)-1]; last.Status != wftypes.StatusError {
		t.Fatalf("last update = %s", last.Status)
	}
	if got := merged(updates); !reflect.DeepEqual(got, want) {
		t.Fatalf("the watchers hold %v, want %v", got, want)
	}
}
