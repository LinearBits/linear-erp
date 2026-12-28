package workflowsvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// scriptedExecutor records what every run received and answers with run, or
// with a completed execution when run is nil.
type scriptedExecutor struct {
	stubGraphExecutor
	mu   sync.Mutex
	envs []nodes.Env
	ctxs []context.Context
	run  func(ctx context.Context, wf *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error)
}

func (e *scriptedExecutor) ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	e.mu.Lock()
	e.envs = append(e.envs, env)
	e.ctxs = append(e.ctxs, ctx)
	run := e.run
	e.mu.Unlock()
	if run != nil {
		return run(ctx, wf, env)
	}
	return &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, nil
}

func (e *scriptedExecutor) calls() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.envs)
}

func (e *scriptedExecutor) env(i int) nodes.Env {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.envs[i]
}

func (e *scriptedExecutor) ctx(i int) context.Context {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ctxs[i]
}

// blockUntilCancelled is an executor run that reports started, waits for its
// context to end and then answers the way the engine does for a stopped run:
// cancelled, with the results of the nodes that had finished.
func blockUntilCancelled(started chan<- struct{}) func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
	return func(ctx context.Context, _ *wftypes.Workflow, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
		started <- struct{}{}
		<-ctx.Done()
		return &wftypes.WorkflowExecution{
			Status: wftypes.StatusCancelled,
			NodeExecutions: []wftypes.NodeExecution{
				{NodeID: "n1", Status: wftypes.StatusCompleted, Outputs: map[string]any{"total": 42}},
			},
		}, nil
	}
}

const (
	runTenant  = "t1"
	runCompany = "c1"
	runOwner   = "owner-1"
)

// systemCtx is a context without a signed-in user: scheduler, event listener,
// public webhook.
func systemCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: runTenant, CompanyID: runCompany})
}

func userCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: runTenant, CompanyID: runCompany, UserID: "u1", Role: "manager"})
}

// runWorkflowVersion is the updatedAt of the workflow newRunService serves.
var runWorkflowVersion = time.Date(2026, 10, 8, 9, 30, 0, 250000000, time.UTC)

func newRunService(executor GraphExecutor) (*Service, *memoryRepo) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{
		ID: "wf-1", Name: "Order follow-up", Enabled: true, CreatedBy: runOwner,
		Nodes:     []wftypes.Node{{ID: "n1", Type: "receive-erp-event"}},
		UpdatedAt: runWorkflowVersion,
	}
	return runServiceOver(repo, executor), repo
}

// runServiceOver is a process serving runs from repo: a second one over the
// same repo is the server after a restart.
func runServiceOver(repo *memoryRepo, executor GraphExecutor) *Service {
	return New(Config{
		Repo: repo, Exec: executor, TriggerVault: stubVault{},
		EnvForContext: func(context.Context) nodes.Env { return nodes.Env{} },
	})
}

// stubVault seals by prefixing, so a test can tell a sealed value from a raw one.
type stubVault struct{}

func (stubVault) Encrypt(plaintext, companyID string) (string, error) {
	return "enc:" + companyID + ":" + plaintext, nil
}

func (stubVault) Decrypt(ciphertext, companyID string) (string, error) {
	plaintext, ok := strings.CutPrefix(ciphertext, "enc:"+companyID+":")
	if !ok {
		return "", errors.New("stub vault: sealed for another company")
	}
	return plaintext, nil
}

// runTest starts a test run and waits for it to finish.
func runTest(t *testing.T, svc *Service, ctx context.Context, params map[string]any) *wftypes.WorkflowExecution {
	t.Helper()
	exec, err := svc.ExecuteTestAsync(ctx, "wf-1", params)
	if err != nil {
		t.Fatalf("ExecuteTestAsync: %v", err)
	}
	waitForRuns(t, svc)
	return exec
}

func waitForRuns(t *testing.T, svc *Service) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		svc.cfg.AsyncWg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runs did not finish")
	}
}

func saleCreated() *nodes.ERPTriggerData {
	return &nodes.ERPTriggerData{
		EventType: "sale.created", TenantID: runTenant, CompanyID: runCompany, ActorID: "cashier-7",
		EntityID: "s-1", Timestamp: "2026-10-05T09:00:00Z",
		Payload: map[string]any{"id": "s-1", "total": 150.5, "access_token": "tok-123"},
	}
}

// Retrying an event-triggered run used to replay it with no trigger at all:
// receive-erp-event produced an empty payload and every condition ran against {}.
func TestRetryReplaysTheOriginalTriggerPayload(t *testing.T) {
	executor := &scriptedExecutor{run: func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
		return &wftypes.WorkflowExecution{Status: wftypes.StatusError, Error: "smtp down"}, nil
	}}
	svc, repo := newRunService(executor)

	env := nodes.Env{ERPTrigger: saleCreated(), Parameters: map[string]any{idempotencyParam: "sale.created:s-1:wf-1:t0", "region": "eu"}}
	original, err := svc.ExecuteTrigger(systemCtx(), "wf-1", env)
	if err != nil {
		t.Fatalf("ExecuteTrigger: %v", err)
	}
	if original.Status != wftypes.StatusError || original.Mode != wftypes.ExecutionModeEvent {
		t.Fatalf("original status=%q mode=%q, want error/event", original.Status, original.Mode)
	}

	retry, err := svc.RetryExecution(userCtx(), original.ID, wftypes.RetryExecutionRequest{})
	if err != nil {
		t.Fatalf("RetryExecution: %v", err)
	}
	waitForRuns(t, svc)

	if executor.calls() != 2 {
		t.Fatalf("executor calls = %d, want 2", executor.calls())
	}
	replayed := executor.env(1)
	if replayed.ERPTrigger == nil {
		t.Fatal("the retry ran without the trigger payload")
	}
	if got := *replayed.ERPTrigger; got.EventType != "sale.created" || got.EntityID != "s-1" || got.ActorID != "cashier-7" ||
		got.Timestamp != "2026-10-05T09:00:00Z" || got.Payload["total"] != 150.5 || got.Payload["access_token"] != "tok-123" {
		t.Fatalf("replayed trigger = %+v, want the original event", got)
	}
	if replayed.Parameters["region"] != "eu" {
		t.Fatalf("replayed parameters = %v, want the original ones", replayed.Parameters)
	}
	if _, reused := replayed.Parameters[idempotencyParam]; reused {
		t.Fatal("a retry is a new attempt and must not carry the original idempotency key")
	}
	// Its key is its place among the original's retries, never the original's own.
	if retry.ID == original.ID || retry.RetryOf != original.ID || retry.Mode != wftypes.ExecutionModeRetry || retry.DeduplicationKey != "retry:"+original.ID+":1" {
		t.Fatalf("retry = id %q retryOf %q mode %q key %q", retry.ID, retry.RetryOf, retry.Mode, retry.DeduplicationKey)
	}
	if stored := repo.stored(retry.ID); stored == nil || stored.RetryOf != original.ID || stored.Mode != wftypes.ExecutionModeRetry {
		t.Fatalf("stored retry = %+v", stored)
	}
}

// The trigger payload is stored sealed and never reaches a client; the
// parameters are shown with credentials redacted.
func TestRunInputIsSealedAndRedactedForClients(t *testing.T) {
	svc, repo := newRunService(&scriptedExecutor{})
	env := nodes.Env{ERPTrigger: saleCreated(), Parameters: map[string]any{"region": "eu", "apiKey": "sk-live-1"}}
	exec, err := svc.ExecuteTrigger(systemCtx(), "wf-1", env)
	if err != nil {
		t.Fatalf("ExecuteTrigger: %v", err)
	}
	stored := repo.stored(exec.ID)
	if stored.Input == nil || stored.Input.TriggerKind != wftypes.TriggerKindERPEvent || !strings.HasPrefix(stored.Input.Trigger, "enc:") {
		t.Fatalf("stored input = %+v, want a sealed erp_event payload", stored.Input)
	}

	read, err := svc.GetExecution(userCtx(), exec.ID)
	if err != nil {
		t.Fatalf("GetExecution: %v", err)
	}
	body, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{"tok-123", "sk-live-1", "enc:", "access_token"} {
		if strings.Contains(string(body), leaked) {
			t.Fatalf("execution JSON leaks %q: %s", leaked, body)
		}
	}
	if read.TriggerKind != wftypes.TriggerKindERPEvent || read.Parameters["region"] != "eu" || read.ActingAs != "owner:"+runOwner {
		t.Fatalf("client view = kind %q params %v actingAs %q", read.TriggerKind, read.Parameters, read.ActingAs)
	}
}

func TestRetryRules(t *testing.T) {
	t.Run("a completed run cannot be retried", func(t *testing.T) {
		svc, _ := newRunService(&scriptedExecutor{})
		exec, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{ERPTrigger: saleCreated()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RetryExecution(userCtx(), exec.ID, wftypes.RetryExecutionRequest{}); !apperr.IsBadRequest(err) {
			t.Fatalf("retry of a completed run: %v, want bad request", err)
		}
	})

	t.Run("a retried test run stays a test run and may run a disabled workflow", func(t *testing.T) {
		executor := &scriptedExecutor{run: func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
			return &wftypes.WorkflowExecution{Status: wftypes.StatusError, Error: "boom"}, nil
		}}
		svc, repo := newRunService(executor)
		repo.workflows["wf-1"].Enabled = false
		test := runTest(t, svc, userCtx(), map[string]any{"orderId": "o-1"})
		retry, err := svc.RetryExecution(userCtx(), test.ID, wftypes.RetryExecutionRequest{})
		if err != nil {
			t.Fatalf("retry of a test run on a disabled workflow: %v", err)
		}
		waitForRuns(t, svc)
		if retry.Mode != wftypes.ExecutionModeTest || !executor.env(1).TestRun || executor.env(1).Parameters["orderId"] != "o-1" {
			t.Fatalf("retry mode=%q env=%+v", retry.Mode, executor.env(1))
		}
	})

	t.Run("a production retry needs the workflow enabled", func(t *testing.T) {
		executor := &scriptedExecutor{run: func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
			return &wftypes.WorkflowExecution{Status: wftypes.StatusError}, nil
		}}
		svc, repo := newRunService(executor)
		exec, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
		if err != nil {
			t.Fatal(err)
		}
		waitForRuns(t, svc)
		repo.mu.Lock()
		repo.workflows["wf-1"].Enabled = false
		repo.mu.Unlock()
		if _, err := svc.RetryExecution(userCtx(), exec.ID, wftypes.RetryExecutionRequest{}); !apperr.IsBadRequest(err) {
			t.Fatalf("retry on a disabled workflow: %v, want bad request", err)
		}
	})

	t.Run("a run whose trigger payload was not recorded is refused, not replayed empty", func(t *testing.T) {
		executor := &scriptedExecutor{run: func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
			return &wftypes.WorkflowExecution{Status: wftypes.StatusError}, nil
		}}
		svc, _ := newRunService(executor)
		svc.cfg.TriggerVault = nil // nothing to seal the payload with
		exec, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{ERPTrigger: saleCreated()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RetryExecution(userCtx(), exec.ID, wftypes.RetryExecutionRequest{}); !apperr.IsConflict(err) {
			t.Fatalf("retry without a recorded payload: %v, want conflict", err)
		}
		if executor.calls() != 1 {
			t.Fatalf("executor calls = %d, the retry must not run", executor.calls())
		}
	})
}

// Every trigger kind round-trips through the stored snapshot.
func TestTriggerSnapshotRoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		env   nodes.Env
		kind  string
		check func(nodes.Env) bool
	}{
		{"erp event", nodes.Env{ERPTrigger: saleCreated()}, wftypes.TriggerKindERPEvent, func(e nodes.Env) bool {
			return e.ERPTrigger != nil && e.ERPTrigger.EntityID == "s-1"
		}},
		{"http", nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST", Path: "/hook", Body: `{"a":1}`, Headers: map[string]string{"x-id": "7"}}}, wftypes.TriggerKindHTTP, func(e nodes.Env) bool {
			td, ok := e.HTTPTrigger.(*wfhttp.HTTPTriggerData)
			return ok && td.Method == "POST" && td.Body == `{"a":1}` && td.Headers["x-id"] == "7"
		}},
		{"schedule", nodes.Env{CronTrigger: &nodes.CronTriggerData{ScheduledAt: "2026-10-05T09:00:00+03:00", Expression: "0 9 * * *", Timezone: "Asia/Riyadh"}}, wftypes.TriggerKindSchedule, func(e nodes.Env) bool {
			return e.CronTrigger != nil && e.CronTrigger.ScheduledAt == "2026-10-05T09:00:00+03:00" && e.CronTrigger.Timezone == "Asia/Riyadh"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newRunService(&scriptedExecutor{})
			trigger := triggerOf(tc.env)
			if trigger.kind != tc.kind {
				t.Fatalf("kind = %q, want %q", trigger.kind, tc.kind)
			}
			input := svc.captureRunInput(systemCtx(), tc.env, trigger, "", "owner:"+runOwner)
			replayed, err := svc.replayEnv(userCtx(), &wftypes.WorkflowExecution{ID: "e1", CompanyID: runCompany, Input: input})
			if err != nil {
				t.Fatalf("replayEnv: %v", err)
			}
			if !tc.check(replayed) {
				t.Fatalf("replayed env = %+v", replayed)
			}
		})
	}
}

// started_at, runtime_version and the definition snapshot used to be lost on
// every path that creates the row before the run (async, reserved, retried).
func TestRunsRecordStartRuntimeAndDefinition(t *testing.T) {
	starts := map[string]func(*Service) (*wftypes.WorkflowExecution, error){
		"async": func(svc *Service) (*wftypes.WorkflowExecution, error) {
			return svc.ExecuteAsync(userCtx(), "wf-1", nil)
		},
		"trigger async": func(svc *Service) (*wftypes.WorkflowExecution, error) {
			return svc.ExecuteTriggerAsync(systemCtx(), "wf-1", nodes.Env{ERPTrigger: saleCreated()})
		},
		"idempotent trigger": func(svc *Service) (*wftypes.WorkflowExecution, error) {
			return svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{ERPTrigger: saleCreated(), Parameters: map[string]any{idempotencyParam: "k1"}})
		},
		"test run": func(svc *Service) (*wftypes.WorkflowExecution, error) {
			return svc.ExecuteTestAsync(userCtx(), "wf-1", nil)
		},
	}
	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			svc, repo := newRunService(&scriptedExecutor{})
			exec, err := start(svc)
			if err != nil {
				t.Fatalf("start: %v", err)
			}
			if exec.Definition == nil || len(exec.Definition.Nodes) != 1 || exec.RuntimeVersion == "" {
				t.Fatalf("returned record lacks the definition snapshot or runtime version: %+v", exec)
			}
			// The run names the save it executed, so the designer can tell whether it ran the latest one.
			if want := "2026-10-08T09:30:00.25Z"; exec.WorkflowVersion != want {
				t.Fatalf("workflow version = %q, want the workflow's updatedAt %q", exec.WorkflowVersion, want)
			}
			waitForRuns(t, svc)
			stored := repo.stored(exec.ID)
			if stored.Status != wftypes.StatusCompleted {
				t.Fatalf("stored status = %q", stored.Status)
			}
			if stored.StartedAt == nil || stored.EndedAt == nil || stored.EndedAt.Before(*stored.StartedAt) {
				t.Fatalf("startedAt=%v endedAt=%v, want both recorded", stored.StartedAt, stored.EndedAt)
			}
			if stored.RuntimeVersion == "" || stored.Definition == nil || len(stored.Definition.Nodes) != 1 {
				t.Fatalf("stored runtimeVersion=%q definition=%+v", stored.RuntimeVersion, stored.Definition)
			}
		})
	}
}

// A user cancel flips the row first; the run's final write used to be dropped
// (and logged as an error), losing every node result.
func TestCancelledRunKeepsItsNodeResults(t *testing.T) {
	started := make(chan struct{}, 1)
	executor := &scriptedExecutor{run: blockUntilCancelled(started)}
	svc, repo := newRunService(executor)

	exec, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	// What the cancel endpoint does: flip the row, then stop the local run.
	cancel, ok := svc.cfg.Cancels.Load(exec.ID)
	if !ok {
		t.Fatal("a running execution must be registered for cancellation")
	}
	if !repo.cancelExecution(exec.ID) {
		t.Fatal("the run was not running when cancelled")
	}
	cancel.(context.CancelFunc)()
	waitForRuns(t, svc)

	stored := repo.stored(exec.ID)
	if stored.Status != wftypes.StatusCancelled {
		t.Fatalf("status = %q, want cancelled", stored.Status)
	}
	if len(stored.NodeExecutions) != 1 || stored.NodeExecutions[0].NodeID != "n1" {
		t.Fatalf("node results = %+v, want the node that finished before the cancel", stored.NodeExecutions)
	}
	if stored.Definition == nil || len(stored.Definition.Nodes) != 1 || stored.StartedAt == nil {
		t.Fatalf("cancelled run lost its definition or start time: %+v", stored)
	}
}

// A synchronous run used to execute and be persisted with the caller's
// context: when a webhook sender timed out mid-run, the run was cancelled and
// no record of it (or of its side effects) was left. Only the wait is the
// caller's: when the caller goes away the call returns at once (so the
// scheduler and the event listener stop without sitting out a run) while the
// run carries on and is recorded.
func TestSynchronousRunSurvivesCallerDisconnect(t *testing.T) {
	starts := map[string]func(*Service, context.Context) (*wftypes.WorkflowExecution, error){
		"test webhook": func(svc *Service, ctx context.Context) (*wftypes.WorkflowExecution, error) {
			return svc.ExecuteTrigger(ctx, "wf-1", nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}, TestRun: true})
		},
		"trigger": func(svc *Service, ctx context.Context) (*wftypes.WorkflowExecution, error) {
			return svc.ExecuteTrigger(ctx, "wf-1", nodes.Env{ERPTrigger: saleCreated(), Parameters: map[string]any{idempotencyParam: "k1"}})
		},
	}
	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			callerCtx, disconnect := context.WithCancel(userCtx())
			defer disconnect()
			callerReturned := make(chan struct{})
			var svc *Service
			var repo *memoryRepo
			var duringRun *wftypes.WorkflowExecution
			executor := &scriptedExecutor{run: func(ctx context.Context, _ *wftypes.Workflow, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
				duringRun = repo.onlyExecution()
				disconnect()
				<-callerReturned
				if ctx.Err() != nil {
					//nolint:nilerr // intentional fallback/not-found return
					return &wftypes.WorkflowExecution{Status: wftypes.StatusCancelled}, nil
				}
				return &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, nil
			}}
			svc, repo = newRunService(executor)

			// The run cannot end before the caller has returned, so a caller
			// that waited for it would hang here.
			exec, err := start(svc, callerCtx)
			if exec != nil || !errors.Is(err, context.Canceled) {
				t.Fatalf("exec=%+v err=%v, want the caller's own cancellation: it stopped waiting", exec, err)
			}
			close(callerReturned)
			waitForRuns(t, svc)

			if duringRun == nil || duringRun.Status != wftypes.StatusExecuting {
				t.Fatalf("row while running = %+v, want an executing row (visible and cancellable)", duringRun)
			}
			stored := repo.onlyExecution()
			if stored == nil || stored.Status != wftypes.StatusCompleted || stored.EndedAt == nil {
				t.Fatalf("stored = %+v, the caller's disconnect must not cancel the run or lose its record", stored)
			}
			if _, bounded := executor.ctx(0).Deadline(); !bounded {
				t.Fatal("a synchronous run must be bounded by the run timeout")
			}
		})
	}
}

// The studio's Run button: a disabled draft runs as a test run, never as a
// production run, and test runs stay out of production history.
func TestTestRunExecutesADisabledDraft(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, repo := newRunService(executor)
	repo.workflows["wf-1"].Enabled = false

	if _, err := svc.ExecuteAsync(userCtx(), "wf-1", nil); !apperr.IsBadRequest(err) {
		t.Fatalf("production run of a disabled workflow: %v, want bad request", err)
	}
	studio, err := svc.ExecuteTestAsync(userCtx(), "wf-1", map[string]any{"orderId": "o-1"})
	if err != nil {
		t.Fatalf("ExecuteTestAsync on a disabled workflow: %v", err)
	}
	if studio.ID == "" || studio.Status != wftypes.StatusSubmitted || studio.Mode != wftypes.ExecutionModeTest {
		t.Fatalf("test run = %+v, want a submitted mode=test record with an id", studio)
	}
	waitForRuns(t, svc)
	webhook, err := svc.ExecuteTrigger(userCtx(), "wf-1", nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}, TestRun: true})
	if err != nil {
		t.Fatalf("test webhook on a disabled workflow: %v", err)
	}
	for _, exec := range []*wftypes.WorkflowExecution{studio, webhook} {
		if stored := repo.stored(exec.ID); stored.Mode != wftypes.ExecutionModeTest || stored.Status != wftypes.StatusCompleted {
			t.Fatalf("stored test run = mode %q status %q", stored.Mode, stored.Status)
		}
	}
	if !executor.env(0).TestRun || executor.env(0).Parameters["orderId"] != "o-1" {
		t.Fatalf("test run env = %+v", executor.env(0))
	}

	production, err := svc.ListExecutions(userCtx(), wftypes.ExecutionListFilter{})
	if err != nil || production.Total != 0 {
		t.Fatalf("production history total = %d (err %v), test runs must not appear", production.Total, err)
	}
	withTests, err := svc.ListExecutions(userCtx(), wftypes.ExecutionListFilter{IncludeTest: true})
	if err != nil || withTests.Total != 2 {
		t.Fatalf("history with test runs total = %d (err %v), want 2", withTests.Total, err)
	}
}

// A duplicate idempotency key on the async path used to surface as a 500.
func TestDuplicateIdempotencyKeyOnAsyncStartIsAConflict(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, _ := newRunService(executor)
	params := map[string]any{idempotencyParam: "order-42"}

	first, err := svc.ExecuteAsync(userCtx(), "wf-1", params)
	if err != nil {
		t.Fatalf("first start: %v", err)
	}
	waitForRuns(t, svc)
	_, err = svc.ExecuteAsync(userCtx(), "wf-1", params)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != 409 {
		t.Fatalf("duplicate start: %v, want a 409", err)
	}
	details, _ := appErr.Details.(map[string]any)
	if details["executionId"] != first.ID {
		t.Fatalf("conflict details = %v, want the id of the run holding the key (%s)", appErr.Details, first.ID)
	}
	if executor.calls() != 1 {
		t.Fatalf("executor calls = %d, the duplicate must not run", executor.calls())
	}
}

// A reservation whose run died used to swallow every redelivery of the same
// trigger: the row stayed "submitted" and was returned as if it were the run.
func TestDeadReservationIsReclaimedByRedelivery(t *testing.T) {
	const key = "sale.created:s-1:wf-1:t0"
	reservation := func(updatedAt time.Time) *wftypes.WorkflowExecution {
		return &wftypes.WorkflowExecution{
			ID: idempotentExecutionID(runTenant, runCompany, key), WorkflowID: "wf-1",
			Status: wftypes.StatusExecuting, DeduplicationKey: key, Mode: wftypes.ExecutionModeEvent,
			TenantID: runTenant, CompanyID: runCompany, CreatedAt: updatedAt, UpdatedAt: updatedAt,
		}
	}
	env := nodes.Env{ERPTrigger: saleCreated(), Parameters: map[string]any{idempotencyParam: key}}

	t.Run("a reservation without a heartbeat is taken over and run", func(t *testing.T) {
		executor := &scriptedExecutor{}
		svc, repo := newRunService(executor)
		dead := reservation(time.Now().Add(-2 * staleRunAfter))
		repo.executions[dead.ID] = dead

		exec, err := svc.ExecuteTrigger(systemCtx(), "wf-1", env)
		if err != nil {
			t.Fatalf("redelivery: %v", err)
		}
		if executor.calls() != 1 {
			t.Fatalf("executor calls = %d, the redelivered event must run", executor.calls())
		}
		if exec.ID != dead.ID || repo.stored(dead.ID).Status != wftypes.StatusCompleted {
			t.Fatalf("exec id=%q stored status=%q, want the reservation completed in place", exec.ID, repo.stored(dead.ID).Status)
		}
	})

	t.Run("a live reservation is a duplicate", func(t *testing.T) {
		executor := &scriptedExecutor{}
		svc, repo := newRunService(executor)
		live := reservation(time.Now())
		repo.executions[live.ID] = live

		exec, err := svc.ExecuteTrigger(systemCtx(), "wf-1", env)
		if err != nil {
			t.Fatalf("redelivery: %v", err)
		}
		if executor.calls() != 0 || exec.ID != live.ID || exec.Status != wftypes.StatusExecuting {
			t.Fatalf("calls=%d exec=%+v, want the live run returned untouched", executor.calls(), exec)
		}
	})
}

// The reaper settles runs whose process died and releases their idempotency
// key, so the trigger can be delivered again.
func TestStaleRunSweep(t *testing.T) {
	const key = "sale.created:s-1:wf-1:t0"
	executor := &scriptedExecutor{}
	svc, repo := newRunService(executor)
	now := time.Now()
	silent := now.Add(-2 * staleRunAfter)
	longAgo := now.Add(-(runTimeout() + 2*runOverrunGrace))
	rows := map[string]*wftypes.WorkflowExecution{
		"dead": {ID: idempotentExecutionID(runTenant, runCompany, key), DeduplicationKey: key, Status: wftypes.StatusExecuting,
			CreatedAt: silent, StartedAt: &silent, UpdatedAt: silent},
		"dead-submitted": {ID: "e-submitted", Status: wftypes.StatusSubmitted, CreatedAt: silent, UpdatedAt: silent},
		"overrun":        {ID: "e-overrun", Status: wftypes.StatusExecuting, CreatedAt: longAgo, StartedAt: &longAgo, UpdatedAt: now},
		"alive":          {ID: "e-alive", Status: wftypes.StatusExecuting, CreatedAt: now, StartedAt: &now, UpdatedAt: now},
		"finished":       {ID: "e-done", Status: wftypes.StatusCompleted, CreatedAt: silent, UpdatedAt: silent},
	}
	for _, row := range rows {
		row.WorkflowID, row.TenantID, row.CompanyID = "wf-1", runTenant, runCompany
		repo.executions[row.ID] = row
	}

	if failed := svc.sweepStaleRuns(context.Background()); failed != 3 {
		t.Fatalf("sweep failed %d runs, want 3", failed)
	}
	dead := repo.stored(rows["dead"].ID)
	if dead.Status != wftypes.StatusError || dead.Error != wftypes.ErrorRunInterrupted || dead.DeduplicationKey != "" || dead.EndedAt == nil {
		t.Fatalf("dead run = %+v, want an interrupted error with the key released", dead)
	}
	if got := repo.stored("e-submitted"); got.Status != wftypes.StatusError || got.Error != wftypes.ErrorRunInterrupted {
		t.Fatalf("dead submitted run = status %q error %q", got.Status, got.Error)
	}
	if got := repo.stored("e-overrun"); got.Status != wftypes.StatusError || got.Error != wftypes.ErrorRunOverran {
		t.Fatalf("overrun = status %q error %q", got.Status, got.Error)
	}
	if got := repo.stored("e-alive"); got.Status != wftypes.StatusExecuting {
		t.Fatalf("a run with a fresh heartbeat was failed: %+v", got)
	}
	if got := repo.stored("e-done"); got.Status != wftypes.StatusCompleted {
		t.Fatalf("a finished run was touched: %+v", got)
	}

	// The released key lets the same trigger run again, in the same row.
	exec, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{ERPTrigger: saleCreated(), Parameters: map[string]any{idempotencyParam: key}})
	if err != nil {
		t.Fatalf("redelivery after the sweep: %v", err)
	}
	rerun := repo.stored(rows["dead"].ID)
	if executor.calls() != 1 || exec.ID != rows["dead"].ID || rerun.Status != wftypes.StatusCompleted || rerun.Error != "" || rerun.DeduplicationKey != key {
		t.Fatalf("calls=%d rerun=%+v, want the redelivered trigger completed under its key", executor.calls(), rerun)
	}
}

// Cancel only stops a run on the replica that owns it unless the run itself
// notices: the heartbeat is how it does.
func TestHeartbeatStopsARunCancelledOnAnotherReplica(t *testing.T) {
	started := make(chan struct{}, 1)
	svc, repo := newRunService(&scriptedExecutor{run: blockUntilCancelled(started)})
	svc.runs.heartbeat = 5 * time.Millisecond

	exec, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	// Another replica flips the row; this process's cancel registry is untouched.
	if !repo.cancelExecution(exec.ID) {
		t.Fatal("the run was not running when cancelled")
	}
	waitForRuns(t, svc)
	stored := repo.stored(exec.ID)
	if stored.Status != wftypes.StatusCancelled || len(stored.NodeExecutions) != 1 {
		t.Fatalf("stored = status %q nodes %d, want cancelled with its node results", stored.Status, len(stored.NodeExecutions))
	}
}

func TestHeartbeatKeepsARunningExecutionFresh(t *testing.T) {
	svc, repo := newRunService(&scriptedExecutor{run: func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
		time.Sleep(60 * time.Millisecond)
		return &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, nil
	}})
	svc.runs.heartbeat = 5 * time.Millisecond
	runTest(t, svc, userCtx(), nil)
	repo.mu.Lock()
	touches := repo.touches
	repo.mu.Unlock()
	if touches == 0 {
		t.Fatal("a running execution must send heartbeats")
	}
}

// Shutdown used to leave in-flight runs "executing" forever. Interrupted runs
// are recorded as failed with a message that says so, and new runs are refused.
func TestShutdownInterruptsRunsAndRecordsThem(t *testing.T) {
	started := make(chan struct{}, 1)
	svc, repo := newRunService(&scriptedExecutor{run: blockUntilCancelled(started)})
	exec, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started

	if n := svc.InterruptRuns(); n != 1 {
		t.Fatalf("InterruptRuns = %d, want 1", n)
	}
	waitForRuns(t, svc)
	stored := repo.stored(exec.ID)
	if stored.Status != wftypes.StatusError || stored.Error != wftypes.ErrorRunInterrupted {
		t.Fatalf("interrupted run = status %q error %q", stored.Status, stored.Error)
	}
	if len(stored.NodeExecutions) != 1 {
		t.Fatalf("interrupted run lost its node results: %+v", stored.NodeExecutions)
	}
	_, err = svc.ExecuteAsync(userCtx(), "wf-1", nil)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != 503 {
		t.Fatalf("start during shutdown: %v, want 503", err)
	}
}

// A run stopped by a graceful shutdown used to keep its idempotency key: only
// the reaper (the crash path) released it. After a deploy the redelivered
// event was answered with the interrupted row and the workflow never ran.
func TestRunInterruptedByShutdownRunsAgainOnRedelivery(t *testing.T) {
	const key = "sale.created:s-1:wf-1:t0"
	env := nodes.Env{ERPTrigger: saleCreated(), Parameters: map[string]any{idempotencyParam: key}}
	started := make(chan struct{}, 1)
	svc, repo := newRunService(&scriptedExecutor{run: blockUntilCancelled(started)})
	go func() { _, _ = svc.ExecuteTrigger(systemCtx(), "wf-1", env) }()
	<-started

	svc.InterruptRuns()
	waitForRuns(t, svc)
	id := idempotentExecutionID(runTenant, runCompany, key)
	interrupted := repo.stored(id)
	if interrupted == nil || interrupted.Status != wftypes.StatusError || interrupted.Error != wftypes.ErrorRunInterrupted {
		t.Fatalf("interrupted run = %+v, want an interrupted error", interrupted)
	}
	if interrupted.DeduplicationKey != "" {
		t.Fatalf("interrupted run still holds key %q: the redelivered trigger would be swallowed", interrupted.DeduplicationKey)
	}

	// The server comes back and the outbox delivers the same event again.
	executor := &scriptedExecutor{}
	restarted := runServiceOver(repo, executor)
	exec, err := restarted.ExecuteTrigger(systemCtx(), "wf-1", env)
	if err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	rerun := repo.stored(id)
	if executor.calls() != 1 || exec.ID != id || rerun.Status != wftypes.StatusCompleted || rerun.Error != "" || rerun.DeduplicationKey != key {
		t.Fatalf("calls=%d exec=%s rerun=%+v, want the redelivered trigger completed in the same row under its key", executor.calls(), exec.ID, rerun)
	}
}

// Shutdown cancels every run it finds, including one whose last node is just
// finishing. Such a run used to be stored as "interrupted ... retry it to run
// again" although it had completed (a retry repeats every side effect), and a
// run that had just failed lost its real error the same way.
func TestRunThatEndedWhileShutdownCancelledItKeepsItsOutcome(t *testing.T) {
	outcomes := map[string]wftypes.WorkflowExecution{
		"completed": {Status: wftypes.StatusCompleted},
		"failed":    {Status: wftypes.StatusError, Error: "smtp down"},
	}
	for name, outcome := range outcomes {
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{}, 1)
			svc, repo := newRunService(&scriptedExecutor{run: func(ctx context.Context, _ *wftypes.Workflow, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
				started <- struct{}{}
				<-ctx.Done() // the last node ignores the cancel and finishes
				result := outcome
				return &result, nil
			}})
			exec, err := svc.ExecuteAsync(userCtx(), "wf-1", map[string]any{idempotencyParam: "order-42"})
			if err != nil {
				t.Fatal(err)
			}
			<-started
			svc.InterruptRuns()
			waitForRuns(t, svc)

			stored := repo.stored(exec.ID)
			if stored.Status != outcome.Status || stored.Error != outcome.Error {
				t.Fatalf("stored = status %q error %q, want the outcome the run reached (%q, %q)", stored.Status, stored.Error, outcome.Status, outcome.Error)
			}
			if stored.DeduplicationKey != "order-42" {
				t.Fatal("a run that reached its outcome keeps its idempotency key: it must not run twice")
			}
		})
	}
}

// A keyed start turned away with 429 "try again shortly" used to keep its key:
// the retry the message asks for was refused as a duplicate of a run that
// never ran, for good.
func TestKeyedStartRejectedByAFullQueueCanBeRetried(t *testing.T) {
	started := make(chan struct{}, 1)
	executor := &scriptedExecutor{run: blockUntilCancelled(started)}
	svc, repo := newRunService(executor)
	svc.cfg.AsyncSem = make(chan struct{}, 1)
	params := map[string]any{idempotencyParam: "order-42"}

	occupying, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	_, err = svc.ExecuteAsync(userCtx(), "wf-1", params)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != 429 {
		t.Fatalf("start over the cap: %v, want 429", err)
	}
	id := idempotentExecutionID(runTenant, runCompany, "order-42")
	if rejected := repo.stored(id); rejected == nil || rejected.Status != wftypes.StatusError || rejected.DeduplicationKey != "" {
		t.Fatalf("rejected run = %+v, want a failed record that no longer holds the key", rejected)
	}

	// The queue frees up and the client retries with the same key.
	stop, _ := svc.cfg.Cancels.Load(occupying.ID)
	stop.(context.CancelFunc)()
	waitForRuns(t, svc)
	executor.mu.Lock()
	executor.run = nil
	executor.mu.Unlock()
	retried, err := svc.ExecuteAsync(userCtx(), "wf-1", params)
	if err != nil {
		t.Fatalf("retry with the same key after a 429: %v", err)
	}
	waitForRuns(t, svc)
	if stored := repo.stored(id); executor.calls() != 2 || retried.ID != id || stored.Status != wftypes.StatusCompleted || stored.DeduplicationKey != "order-42" {
		t.Fatalf("calls=%d retried=%s stored=%+v, want the retry run to completion under its key", executor.calls(), retried.ID, stored)
	}
}

func TestFullRunQueueFailsTheSubmittedRun(t *testing.T) {
	started := make(chan struct{}, 1)
	executor := &scriptedExecutor{run: blockUntilCancelled(started)}
	svc, repo := newRunService(executor)
	svc.cfg.AsyncSem = make(chan struct{}, 1)

	first, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	_, err = svc.ExecuteAsync(userCtx(), "wf-1", nil)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != 429 {
		t.Fatalf("start over the cap: %v, want 429", err)
	}
	rejected := 0
	repo.mu.Lock()
	for id, e := range repo.executions {
		if id == first.ID {
			continue
		}
		rejected++
		if e.Status != wftypes.StatusError || e.Error == "" || e.EndedAt == nil {
			t.Errorf("rejected run = status %q error %q endedAt %v, want a failed run that says why", e.Status, e.Error, e.EndedAt)
		}
	}
	repo.mu.Unlock()
	if rejected != 1 {
		t.Fatalf("rejected rows = %d, want 1", rejected)
	}
	svc.InterruptRuns()
	waitForRuns(t, svc)
}

// Who a run acts as follows who started it: a signed-in user keeps their own
// permissions; every run nobody signed in started (a schedule, an ERP event, a
// signed webhook, bot or email call) acts as the workflow owner. Public
// triggers used to run under a role that existed nowhere, so every ERP step in
// them was refused.
func TestRunPrincipalFollowsTheEntryPoint(t *testing.T) {
	cases := []struct {
		name       string
		ctx        context.Context
		env        nodes.Env
		wantMode   string
		wantRole   string
		wantActing string
		wantAs     string
	}{
		{"schedule acts as the owner", systemCtx(), nodes.Env{CronTrigger: &nodes.CronTriggerData{Expression: "0 9 * * *"}},
			wftypes.ExecutionModeSchedule, "", runOwner, "owner:" + runOwner},
		{"ERP event acts as the owner", systemCtx(), nodes.Env{ERPTrigger: saleCreated()},
			wftypes.ExecutionModeEvent, "", runOwner, "owner:" + runOwner},
		{"HTTP webhook acts as the owner", systemCtx(), nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}},
			wftypes.ExecutionModeWebhook, "", runOwner, "owner:" + runOwner},
		{"a signed-in user keeps their own permissions", userCtx(), nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}, TestRun: true},
			wftypes.ExecutionModeTest, "manager", "", "user:u1"},
		{"a caller with a role and no user keeps the role", tenant.WithScope(context.Background(), tenant.Scope{TenantID: runTenant, CompanyID: runCompany, Role: "platform_admin"}),
			nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}},
			wftypes.ExecutionModeWebhook, "platform_admin", "", "role:platform_admin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executor := &scriptedExecutor{}
			svc, repo := newRunService(executor)
			// Saved as a manual workflow: the trigger column must not decide.
			repo.workflows["wf-1"].Trigger = wftypes.TriggerManual
			exec, err := svc.ExecuteTrigger(tc.ctx, "wf-1", tc.env)
			if err != nil {
				t.Fatalf("ExecuteTrigger: %v", err)
			}
			runCtx := executor.ctx(0)
			if got := tenant.FromContext(runCtx).Role; got != tc.wantRole {
				t.Errorf("run role = %q, want %q", got, tc.wantRole)
			}
			if got := nodes.ActingUser(runCtx); got != tc.wantActing {
				t.Errorf("acting user = %q, want %q", got, tc.wantActing)
			}
			stored := repo.stored(exec.ID)
			if stored.Mode != tc.wantMode || stored.Input.ActingAs != tc.wantAs {
				t.Errorf("stored mode=%q actingAs=%q, want %q / %q", stored.Mode, stored.Input.ActingAs, tc.wantMode, tc.wantAs)
			}
		})
	}
}

// Retrying a run somebody outside started replays their payload with the
// permissions of the user who pressed Retry, exactly like the retry of a
// scheduled or event run: the retry is that user's own action and is recorded
// as such (started by, acting as).
func TestRetryOfAWebhookRunActsAsTheRetryingUser(t *testing.T) {
	triggers := map[string]nodes.Env{
		wftypes.TriggerKindHTTP: {HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST", Body: `{"action":"delete all sales"}`}},
	}
	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: runTenant, CompanyID: runCompany, UserID: "admin-1", Role: "admin"})
	for kind, env := range triggers {
		t.Run(kind, func(t *testing.T) {
			executor := &scriptedExecutor{run: func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
				return &wftypes.WorkflowExecution{Status: wftypes.StatusError, Error: "workflow run is not allowed to delete sale"}, nil
			}}
			svc, repo := newRunService(executor)
			original, err := svc.ExecuteTrigger(systemCtx(), "wf-1", env)
			if err != nil {
				t.Fatalf("ExecuteTrigger: %v", err)
			}

			retry, err := svc.RetryExecution(admin, original.ID, wftypes.RetryExecutionRequest{})
			if err != nil {
				t.Fatalf("RetryExecution: %v", err)
			}
			waitForRuns(t, svc)
			if got := triggerOf(executor.env(1)).kind; got != kind {
				t.Fatalf("replayed trigger kind = %q, want the original %s payload", got, kind)
			}
			runCtx := executor.ctx(1)
			if scope := tenant.FromContext(runCtx); scope.Role != "admin" || scope.UserID != "admin-1" || nodes.ActingUser(runCtx) != "" {
				t.Fatalf("retry runs as role=%q user=%q acting=%q, want the retrying administrator",
					scope.Role, scope.UserID, nodes.ActingUser(runCtx))
			}
			stored := repo.stored(retry.ID)
			if stored.Input.ActingAs != "user:admin-1" || stored.Input.StartedBy != "admin-1" {
				t.Fatalf("stored actingAs=%q startedBy=%q, want the administrator who retried", stored.Input.ActingAs, stored.Input.StartedBy)
			}
		})
	}
}

// A run executes under a context detached from its caller, so everything the
// caller's context carried for the run must be copied over: the company scope
// and the event origin the loop guard reads.
func TestRunContextKeepsScopeAndEventOrigin(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, _ := newRunService(executor)
	origin := events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 2}
	ctx := events.WithWorkflowOrigin(systemCtx(), origin)
	if _, err := svc.ExecuteTrigger(ctx, "wf-1", nodes.Env{ERPTrigger: saleCreated()}); err != nil {
		t.Fatal(err)
	}
	runCtx := executor.ctx(0)
	if scope := tenant.FromContext(runCtx); scope.TenantID != runTenant || scope.CompanyID != runCompany {
		t.Fatalf("run scope = %+v, want the caller's tenant and company", scope)
	}
	if got, ok := events.WorkflowOriginFromContext(runCtx); !ok || got != origin {
		t.Fatalf("run event origin = %+v (set %v), want %+v", got, ok, origin)
	}
}

// The reaper sweeps as soon as it starts, so runs orphaned by the previous
// process are settled at startup rather than a minute later, and it stops with
// its context.
func TestReapStaleRunsSweepsAtStartupAndStopsWithItsContext(t *testing.T) {
	svc, repo := newRunService(&scriptedExecutor{})
	silent := time.Now().Add(-2 * staleRunAfter)
	repo.executions["e-orphan"] = &wftypes.WorkflowExecution{
		ID: "e-orphan", WorkflowID: "wf-1", TenantID: runTenant, CompanyID: runCompany,
		Status: wftypes.StatusExecuting, CreatedAt: silent, StartedAt: &silent, UpdatedAt: silent,
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.ReapStaleRuns(ctx)
	}()
	deadline := time.After(5 * time.Second)
	for repo.stored("e-orphan").Status != wftypes.StatusError {
		select {
		case <-deadline:
			t.Fatal("the orphaned run was not failed by the startup sweep")
		case <-time.After(5 * time.Millisecond):
		}
	}
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the reaper did not stop with its context")
	}
}
