package workflow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// startedRun is one ExecuteAsync call the capability made.
type startedRun struct {
	workflowID string
	params     map[string]any
}

// fakeWorkflowRuns stands in for the workflow service behind the execute
// capability. byTrigger is every workflow bound to the trigger, visible the
// part of it the signed-in user may see. A key in held is already taken by the
// named execution.
type fakeWorkflowRuns struct {
	byTrigger []string
	visible   []string
	held      map[string]string
	startErr  error
	started   []startedRun
}

func (f *fakeWorkflowRuns) ResolveWorkflowsByTrigger(context.Context, string) ([]string, error) {
	return f.byTrigger, nil
}

func (f *fakeWorkflowRuns) ResolveVisibleWorkflowsByTrigger(context.Context, string) ([]string, error) {
	return f.visible, nil
}

func (f *fakeWorkflowRuns) startedIDs() []string {
	ids := make([]string, len(f.started))
	for i, run := range f.started {
		ids[i] = run.workflowID
	}
	return ids
}

func (f *fakeWorkflowRuns) ExecuteAsync(_ context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	f.started = append(f.started, startedRun{workflowID, params})
	if f.startErr != nil {
		return nil, f.startErr
	}
	key, _ := params[wftypes.IdempotencyParam].(string)
	if holder, taken := f.held[key]; taken {
		return nil, apperr.Conflict("an execution with this idempotency key already exists").
			WithDetails(map[string]any{"executionId": holder, "status": wftypes.StatusExecuting})
	}
	return &wftypes.WorkflowExecution{ID: "exec-" + workflowID}, nil
}

func (f *fakeWorkflowRuns) GetExecution(context.Context, string) (*wftypes.WorkflowExecution, error) {
	return nil, errNotFound
}

func executeRequest(workflowID, dedupeKey string, payload map[string]any) plugincaps.WorkflowExecutionRequest {
	return plugincaps.WorkflowExecutionRequest{
		WorkflowID: workflowID, TenantID: "t1", CompanyID: "c1", PayloadData: payload, DedupeKey: dedupeKey,
	}
}

// The request's DedupeKey used to be dropped, so a module that retried its
// call started the workflow twice. It is now the run's idempotency key, and it
// is added to a copy: the caller's payload is left as it was.
func TestExecuteByTrigger_DedupeKeyBecomesTheIdempotencyKey(t *testing.T) {
	runs := &fakeWorkflowRuns{}
	port := &WorkflowExecuteAdapter{runs: runs}
	payload := map[string]any{"session_id": "s-1"}

	res, err := port.ExecuteByTrigger(context.Background(), executeRequest("wf-1", " close-s-1 ", payload))
	if err != nil || !res.Queued || res.ExecutionID != "exec-wf-1" {
		t.Fatalf("result = %+v err=%v", res, err)
	}
	want := map[string]any{"session_id": "s-1", wftypes.IdempotencyParam: "close-s-1"}
	if len(runs.started) != 1 || !reflect.DeepEqual(runs.started[0].params, want) {
		t.Fatalf("started = %+v, want one run with %v", runs.started, want)
	}
	if _, leaked := payload[wftypes.IdempotencyParam]; leaked {
		t.Fatal("the caller's payload was modified")
	}

	runs.started = nil
	if _, err := port.ExecuteByTrigger(context.Background(), executeRequest("wf-1", "", nil)); err != nil {
		t.Fatal(err)
	}
	if len(runs.started) != 1 || runs.started[0].params != nil {
		t.Fatalf("a request without a key must start a plain run, got %+v", runs.started)
	}
}

// A repeated request is answered with the run that already holds the key: it
// is "already started", not a failure for the caller to report.
func TestExecuteByTrigger_RepeatedRequestAnswersWithTheRunningExecution(t *testing.T) {
	runs := &fakeWorkflowRuns{held: map[string]string{"close-s-1": "exec-first"}}
	port := &WorkflowExecuteAdapter{runs: runs}

	res, err := port.ExecuteByTrigger(context.Background(), executeRequest("wf-1", "close-s-1", nil))
	if err != nil || !res.Queued || res.ExecutionID != "exec-first" || len(res.Errors) != 0 {
		t.Fatalf("result = %+v err=%v, want the execution holding the key and no error", res, err)
	}
}

// Only a duplicate-key conflict means "already started": any other failure,
// and a conflict on a request that sent no key, is reported.
func TestExecuteByTrigger_OtherFailuresAreReported(t *testing.T) {
	cases := map[string]struct {
		err error
		key string
	}{
		"disabled workflow":        {apperr.BadRequest("workflow is disabled"), "k"},
		"conflict without details": {apperr.Conflict("idempotency key conflicts with another execution"), "k"},
		"conflict without a key":   {apperr.Conflict("busy").WithDetails(map[string]any{"executionId": "exec-x"}), ""},
		"unclassified":             {errors.New("connection reset"), "k"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			port := &WorkflowExecuteAdapter{runs: &fakeWorkflowRuns{startErr: tc.err}}
			res, err := port.ExecuteByTrigger(context.Background(), executeRequest("wf-1", tc.key, nil))
			if err != nil || res.Queued || res.ExecutionID != "" || len(res.Errors) != 1 {
				t.Fatalf("result = %+v err=%v, want a reported failure", res, err)
			}
		})
	}
}

// One request by trigger key starts several workflows. Each holds the key
// under its own id: sharing one key, the second workflow would be refused as
// a conflict with the first.
func TestExecuteByTrigger_TriggerKeyFanOutScopesTheKeyPerWorkflow(t *testing.T) {
	runs := &fakeWorkflowRuns{
		byTrigger: []string{"wf-a", "wf-b"},
		held:      map[string]string{"close-s-1:wf-a": "exec-a-first"},
	}
	port := &WorkflowExecuteAdapter{runs: runs}

	res, err := port.ExecuteByTrigger(context.Background(), executeRequest("trigger:pos.session.closed", "close-s-1", nil))
	if err != nil || !res.Queued || len(res.Errors) != 0 {
		t.Fatalf("result = %+v err=%v", res, err)
	}
	var keys []string
	for _, run := range runs.started {
		key, _ := run.params[wftypes.IdempotencyParam].(string)
		keys = append(keys, key)
	}
	if want := []string{"close-s-1:wf-a", "close-s-1:wf-b"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if res.ExecutionID != "exec-wf-b" {
		t.Fatalf("ExecutionID = %q, want the run started last", res.ExecutionID)
	}
}

// executeWorkflow is callable by any user holding workflow:manage, with a
// trigger key of the caller's choice. User B owns an enabled private workflow
// started manually; user A, who may not open it, asks for "trigger:manual".
// The request used to be treated like a module's own trigger and started B's
// workflow as A. It reaches what A may see, and its answer does not name the
// workflow A may not see.
func TestExecuteByTrigger_UserRequestReachesOnlyWorkflowsTheCallerMaySee(t *testing.T) {
	private, own := "wf-private-of-b", "wf-of-a"
	byUser := executeRequest("trigger:manual", "", nil)
	byUser.RequestedByUser = true

	runs := &fakeWorkflowRuns{byTrigger: []string{private, own}, visible: []string{own}}
	res, err := (&WorkflowExecuteAdapter{runs: runs}).ExecuteByTrigger(context.Background(), byUser)
	if err != nil || !res.Queued || res.ExecutionID != "exec-wf-of-a" {
		t.Fatalf("result = %+v err=%v, want the caller's own workflow started", res, err)
	}
	if got := runs.startedIDs(); !reflect.DeepEqual(got, []string{"wf-of-a"}) {
		t.Fatalf("started = %v, want only the workflow the caller may see", got)
	}

	runs = &fakeWorkflowRuns{byTrigger: []string{private}}
	res, err = (&WorkflowExecuteAdapter{runs: runs}).ExecuteByTrigger(context.Background(), byUser)
	if err != nil || res.Queued || len(runs.started) != 0 {
		t.Fatalf("result = %+v started = %v, want nothing started", res, runs.startedIDs())
	}
	want := []string{`no enabled workflows matched trigger "manual"`}
	if !reflect.DeepEqual(res.Errors, want) {
		t.Fatalf("errors = %v, want %v", res.Errors, want)
	}

	// A module firing the same key reaches every workflow bound to it.
	runs = &fakeWorkflowRuns{byTrigger: []string{private, own}, visible: []string{own}}
	if _, err := (&WorkflowExecuteAdapter{runs: runs}).ExecuteByTrigger(context.Background(), executeRequest("trigger:manual", "", nil)); err != nil {
		t.Fatal(err)
	}
	if got := runs.startedIDs(); !reflect.DeepEqual(got, []string{"wf-private-of-b", "wf-of-a"}) {
		t.Fatalf("a module trigger started %v, want every bound workflow", got)
	}
}

func TestGetExecutionStatus_NamesTheMissingExecution(t *testing.T) {
	port := &WorkflowExecuteAdapter{runs: &fakeWorkflowRuns{}}
	_, err := port.GetExecutionStatus(context.Background(), "exec-9")
	if !apperr.IsNotFound(err) || !strings.Contains(err.Error(), "execution not found") {
		t.Fatalf("err = %v, want a not-found naming the execution", err)
	}
}

// workflowLookupPool lists one enabled workflow bound to pos.session.closed
// and records the SQL of every listing and of every single-workflow read,
// which finds nothing.
type workflowLookupPool struct {
	delegateWorkflowPool
	mu       sync.Mutex
	listings []string
	lookups  []string
}

func (p *workflowLookupPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM workflows w") && strings.Contains(sql, "w.enabled") {
		p.mu.Lock()
		p.listings = append(p.listings, sql)
		p.mu.Unlock()
		return &sliceRows{scan: func(dest ...any) error {
			*(dest[0].(*string)) = "wf-1"
			return nil
		}}, nil
	}
	return &sliceRows{done: true}, nil
}

func (p *workflowLookupPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "FROM workflows") && strings.Contains(sql, "WHERE id = $1") {
		p.mu.Lock()
		p.lookups = append(p.lookups, sql)
		p.mu.Unlock()
	}
	return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
}

// privateFilters reports, per recorded single-workflow read, whether it
// applied the caller's private-workflow filter.
func (p *workflowLookupPool) privateFilters() []bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return appliesPrivateFilter(p.lookups)
}

// listingFilters is privateFilters for the recorded listings.
func (p *workflowLookupPool) listingFilters() []bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return appliesPrivateFilter(p.listings)
}

func appliesPrivateFilter(queries []string) []bool {
	out := make([]bool, len(queries))
	for i, sql := range queries {
		out[i] = strings.Contains(sql, "workflow_shares")
	}
	return out
}

// A cashier closing a POS session fires trigger:pos.session.closed. The
// trigger resolves another user's private workflow, and used to fail to start
// it: the start re-read the workflow with the cashier's visibility and
// answered "not found". A start by workflow id is the caller's own run and
// keeps the caller's visibility.
func TestExecuteByTrigger_StartsPrivateWorkflowsItResolvedByKey(t *testing.T) {
	cashier := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier",
	})

	pool := &workflowLookupPool{}
	port := NewWorkflowExecutePort(newDelegateTestHandler(t, pool).svc())
	if _, err := port.ExecuteByTrigger(cashier, executeRequest("trigger:pos.session.closed", "", nil)); err != nil {
		t.Fatal(err)
	}
	if got := pool.listingFilters(); len(got) != 1 || got[0] {
		t.Fatalf("a module trigger resolved workflows with the caller's private filter: %v", got)
	}
	if got := pool.privateFilters(); len(got) != 1 || got[0] {
		t.Fatalf("a start by trigger key read the workflow with the caller's private filter: %v", got)
	}

	pool = &workflowLookupPool{}
	port = NewWorkflowExecutePort(newDelegateTestHandler(t, pool).svc())
	if _, err := port.ExecuteByTrigger(cashier, executeRequest("wf-1", "", nil)); err != nil {
		t.Fatal(err)
	}
	if got := pool.privateFilters(); len(got) != 1 || !got[0] {
		t.Fatalf("a start by workflow id must keep the caller's private filter: %v", got)
	}
}

// The same key named by a user through the executeWorkflow function is that
// user's own request: each workflow the key resolves is read with the user's
// private filter before it is started, so the request neither finds nor
// starts a workflow the user may not open (here the read finds nothing).
func TestExecuteByTrigger_UserRequestByKeyKeepsTheCallersVisibility(t *testing.T) {
	user := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "user-a", Role: "manager",
	})
	req := executeRequest("trigger:pos.session.closed", "", nil)
	req.RequestedByUser = true

	pool := &workflowLookupPool{}
	port := NewWorkflowExecutePort(newDelegateTestHandler(t, pool).svc())
	if _, err := port.ExecuteByTrigger(user, req); err != nil {
		t.Fatal(err)
	}
	if got := pool.listingFilters(); len(got) != 1 {
		t.Fatalf("a user's trigger-key request resolves with one narrow query, got %v", got)
	}
	if got := pool.privateFilters(); len(got) != 1 || !got[0] {
		t.Fatalf("a user's trigger-key request must read each workflow with the user's private filter: %v", got)
	}
}
