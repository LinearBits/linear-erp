package execution

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/flowcontrol"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A delay longer than the default node timeout must finish: the delay node's
// time budget is its own duration plus a margin, not the default budget.
// secretsNode echoes every secret it can read; ran reports that it executed.
type secretsNode struct{ ran *bool }

func (n secretsNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	*n.ran = true
	env, _ := nc.Env.(nodes.Env)
	outputs := map[string]any{}
	for name, value := range env.Secrets {
		outputs[name] = value
	}
	return nodes.NodeResult{Outputs: outputs}, nil
}

func TestExecutor_DelayOutlastsTheDefaultNodeTimeout(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"workflow-delay": flowcontrol.DelayNode{}, "echo": echoNode{}})
	e := NewExecutor(reg, nil)
	e.policy.NodeTimeout = 20 * time.Millisecond
	e.policy.DelayMargin = 2 * time.Second
	wf := &wftypes.Workflow{
		ID: "wf-delay",
		Nodes: []wftypes.Node{
			{ID: "wait", Type: "workflow-delay", Inputs: []wftypes.Parameter{input("delayMs", 150.0)}},
			{ID: "after", Type: "echo"},
		},
		Edges: []wftypes.Edge{{Source: "wait", Target: "after"}},
	}
	exec, byID := mustExecute(t, e, context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	if elapsed, _ := byID["wait"].Outputs["elapsedMs"].(float64); elapsed < 150 {
		t.Fatalf("the delay ended early: %#v", byID["wait"].Outputs)
	}
	if byID["after"].Status != wftypes.StatusCompleted {
		t.Fatalf("after = %+v", byID["after"])
	}
}

// A delay longer than the engine accepts fails the node with the limit in the
// error; it is never shortened.
func TestExecutor_DelayAboveTheCapFailsTheNode(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"workflow-delay": flowcontrol.DelayNode{}})
	wf := &wftypes.Workflow{
		ID:    "wf-delay-cap",
		Nodes: []wftypes.Node{{ID: "wait", Type: "workflow-delay", Inputs: []wftypes.Parameter{input("delayMs", float64(400*24*time.Hour/time.Millisecond))}}},
	}
	started := time.Now()
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if exec.Status != wftypes.StatusError || !strings.Contains(byID["wait"].Error, "longer than the maximum of 8760h0m0s") {
		t.Fatalf("status = %s error=%q", exec.Status, byID["wait"].Error)
	}
	if time.Since(started) > 2*time.Second {
		t.Fatal("a refused delay must not wait")
	}
}

// A node that runs past its budget is an error that says so, and the run goes
// on to record what it skipped.
func TestExecutor_NodeTimeout(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"block": blockingNode{}, "echo": echoNode{}})
	wf := &wftypes.Workflow{
		ID: "wf-node-timeout",
		Nodes: []wftypes.Node{
			{ID: "slow", Type: "block", Metadata: map[string]string{"timeoutMs": "100"}},
			{ID: "after", Type: "echo"},
		},
		Edges: []wftypes.Edge{{Source: "slow", Target: "after"}},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	slow := byID["slow"]
	if exec.Status != wftypes.StatusError || slow.ErrorCode != wftypes.NodeErrTimeout {
		t.Fatalf("status = %s code=%s err=%q", exec.Status, slow.ErrorCode, slow.Error)
	}
	if slow.Error != "the step timed out after 100ms" || slow.ErrorParams["timeoutMs"] != int64(100) {
		t.Fatalf("error = %q params=%#v", slow.Error, slow.ErrorParams)
	}
	if byID["after"].SkipReason != wftypes.SkipUpstreamFailed {
		t.Fatalf("after = %+v", byID["after"])
	}
}

// A run that hits its time limit ends as an error that names the limit (the
// user cancelled nothing), keeps what it produced, and records every node it
// never reached as skipped with the reason.
func TestExecutor_RunTimeoutIsAnErrorNamingTheLimit(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"block": blockingNode{}, "echo": echoNode{}})
	e := NewExecutor(reg, nil)
	e.policy.RunTimeout = 150 * time.Millisecond
	wf := &wftypes.Workflow{
		ID: "wf-run-timeout",
		Nodes: []wftypes.Node{
			{ID: "first", Type: "echo", Inputs: []wftypes.Parameter{input("v", "kept")}},
			{ID: "stuck", Type: "block"},
			{ID: "next", Type: "echo"},
			{ID: "last", Type: "echo"},
		},
		Edges: []wftypes.Edge{
			{Source: "first", Target: "stuck"},
			{Source: "stuck", Target: "next"},
			{Source: "next", Target: "last"},
		},
	}
	exec, byID := mustExecute(t, e, context.Background(), wf)
	if exec.Status != wftypes.StatusError {
		t.Fatalf("status = %s, want error (a timeout is not a cancellation)", exec.Status)
	}
	if exec.Error != "the run timed out after 150ms" {
		t.Fatalf("run error = %q", exec.Error)
	}
	if byID["first"].Status != wftypes.StatusCompleted || byID["first"].Outputs["v"] != "kept" {
		t.Fatalf("first = %+v", byID["first"])
	}
	stuck := byID["stuck"]
	if stuck.Status != wftypes.StatusError || stuck.ErrorCode != wftypes.NodeErrRunTimeout || stuck.Error != exec.Error {
		t.Fatalf("stuck = %s (%s) %q", stuck.Status, stuck.ErrorCode, stuck.Error)
	}
	for _, id := range []string{"next", "last"} {
		if byID[id].Status != wftypes.StatusSkipped || byID[id].SkipReason != wftypes.SkipRunTimedOut {
			t.Fatalf("%s = %+v, want skipped: run timed out", id, byID[id])
		}
	}
	if len(exec.NodeExecutions) != len(wf.Nodes) {
		t.Fatalf("%d node records for %d nodes", len(exec.NodeExecutions), len(wf.Nodes))
	}
}

// A caller's earlier deadline is the run's limit.
func TestExecutor_CallerDeadlineBoundsTheRun(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"block": blockingNode{}})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	exec, _ := mustExecute(t, NewExecutor(reg, nil), ctx, &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{{ID: "n", Type: "block"}}})
	if exec.Status != wftypes.StatusError || exec.Error != "the run timed out after 120ms" {
		t.Fatalf("status = %s error=%q", exec.Status, exec.Error)
	}
}

// The run service wraps the policy's own timeout around its bookkeeping and
// reaches the executor a little later. The deadline that arrives is still the
// policy limit, and the message and the node's params must name that limit,
// not the few milliseconds less that happened to be left.
func TestExecutor_RunTimeoutNamesThePolicyLimitBehindACallerTimeout(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"block": blockingNode{}})
	e := NewExecutor(reg, nil)
	// The caller's head start is a tenth of the policy: 200ms here, so the 25ms
	// of bookkeeping still counts as the policy's limit when a busy machine
	// stretches the sleep several times over.
	e.policy.RunTimeout = 2 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), e.policy.RunTimeout)
	defer cancel()
	time.Sleep(25 * time.Millisecond) // marking the run started, starting its heartbeat
	exec, byID := mustExecute(t, e, ctx, &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{{ID: "n", Type: "block"}}})
	if exec.Status != wftypes.StatusError || exec.Error != "the run timed out after 2s" {
		t.Fatalf("status = %s error=%q", exec.Status, exec.Error)
	}
	if node := byID["n"]; node.ErrorCode != wftypes.NodeErrRunTimeout || node.Error != exec.Error || node.ErrorParams["timeoutMs"] != int64(2000) {
		t.Fatalf("node = %s %q %#v", node.ErrorCode, node.Error, node.ErrorParams)
	}
}

func TestRunLimit(t *testing.T) {
	const policy = 10 * time.Minute
	started := time.Now()
	deadlineIn := func(d time.Duration) context.Context {
		ctx, cancel := context.WithDeadline(context.Background(), started.Add(d))
		t.Cleanup(cancel)
		return ctx
	}
	for _, tc := range []struct {
		name string
		ctx  context.Context
		want time.Duration
	}{
		{"no caller deadline", context.Background(), policy},
		{"the policy's timeout set a moment earlier", deadlineIn(policy - 35*time.Millisecond), policy},
		{"a later caller deadline", deadlineIn(time.Hour), policy},
		{"a materially shorter caller deadline", deadlineIn(90 * time.Second), 90 * time.Second},
		{"a caller deadline just under the head start", deadlineIn(8*time.Minute + 59*time.Second), 8*time.Minute + 59*time.Second},
	} {
		if got := runLimit(tc.ctx, started, policy); got != tc.want {
			t.Errorf("%s: limit = %s, want %s", tc.name, got, tc.want)
		}
	}
}

// Cancelling a run mid-node ends it cancelled, with the interrupted node and
// the unreached ones saying why.
func TestExecutor_CancelMidRun(t *testing.T) {
	started := make(chan struct{})
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"block": blockingNode{started: started},
		"echo":  echoNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-cancel-mid",
		Nodes: []wftypes.Node{
			{ID: "first", Type: "echo"},
			{ID: "stuck", Type: "block"},
			{ID: "next", Type: "echo"},
		},
		Edges: []wftypes.Edge{{Source: "first", Target: "stuck"}, {Source: "stuck", Target: "next"}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		<-started
		cancel()
	}()
	exec, byID := mustExecute(t, NewExecutor(reg, nil), ctx, wf)
	if exec.Status != wftypes.StatusCancelled || exec.Error != "" {
		t.Fatalf("status = %s error=%q", exec.Status, exec.Error)
	}
	if byID["first"].Status != wftypes.StatusCompleted {
		t.Fatalf("first = %+v", byID["first"])
	}
	if byID["stuck"].ErrorCode != wftypes.NodeErrRunCancelled {
		t.Fatalf("stuck = %+v", byID["stuck"])
	}
	if byID["next"].SkipReason != wftypes.SkipRunCancelled {
		t.Fatalf("next = %+v", byID["next"])
	}
}

func TestExecutor_SkipReasons(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"cond": constNode{outputs: map[string]any{"true": true}},
		"fail": errorNode{},
		"echo": echoNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-skip-reasons",
		Nodes: []wftypes.Node{
			{ID: "cond", Type: "cond"},
			{ID: "yes", Type: "echo"},
			{ID: "no", Type: "echo"},
			{ID: "afterNo", Type: "echo"},
			{ID: "boom", Type: "fail"},
			{ID: "afterBoom", Type: "echo"},
			{ID: "recover", Type: "echo", Metadata: map[string]string{"continueOnError": "true"}},
		},
		Edges: []wftypes.Edge{
			{Source: "cond", Target: "yes", SourceOutput: "true"},
			{Source: "cond", Target: "no", SourceOutput: "false"},
			{Source: "no", Target: "afterNo"},
			{Source: "yes", Target: "boom"},
			{Source: "boom", Target: "afterBoom"},
			{Source: "boom", Target: "recover"},
		},
	}
	_, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	want := map[string][2]string{
		"cond":      {wftypes.StatusCompleted, ""},
		"yes":       {wftypes.StatusCompleted, ""},
		"no":        {wftypes.StatusSkipped, wftypes.SkipBranchNotTaken},
		"afterNo":   {wftypes.StatusSkipped, wftypes.SkipUpstreamSkipped},
		"boom":      {wftypes.StatusError, ""},
		"afterBoom": {wftypes.StatusSkipped, wftypes.SkipUpstreamFailed},
		"recover":   {wftypes.StatusCompleted, ""},
	}
	for id, expect := range want {
		if got := [2]string{byID[id].Status, byID[id].SkipReason}; got != expect {
			t.Fatalf("%s = %v, want %v", id, got, expect)
		}
	}
	if byID["boom"].ErrorCode != wftypes.NodeErrFailed || byID["boom"].Attempt != 1 || byID["no"].Attempt != 0 {
		t.Fatalf("boom = %+v / no attempt = %d", byID["boom"], byID["no"].Attempt)
	}
}

// Annotations (notes, groups, shapes) are part of the saved graph but not of
// the run: no record, no effect on ordering or routing, and edges that touch
// them are ignored. The definition snapshot still carries them.
func TestExecutor_IgnoresVisualNodes(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"echo": echoNode{}})
	wf := &wftypes.Workflow{
		ID: "wf-annotated",
		Nodes: []wftypes.Node{
			{ID: "note", Type: "sticky-note"},
			{ID: "a", Type: "echo", Inputs: []wftypes.Parameter{input("v", 1.0)}},
			{ID: "frame", Type: "group"},
			{ID: "b", Type: "echo"},
			{ID: "arrow", Type: "shape"},
			{ID: "memo", Type: "note"},
		},
		Edges: []wftypes.Edge{
			{Source: "a", Target: "b", SourceOutput: "v", TargetInput: "v"},
			{Source: "note", Target: "b", SourceOutput: "text", TargetInput: "v"},
			{Source: "a", Target: "frame"},
			{Source: "arrow", Target: "memo"},
		},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	if len(exec.NodeExecutions) != 2 || byID["a"].Status != wftypes.StatusCompleted || byID["b"].Outputs["v"] != 1.0 {
		t.Fatalf("node executions = %+v", exec.NodeExecutions)
	}
	if exec.Definition == nil || len(exec.Definition.Nodes) != len(wf.Nodes) {
		t.Fatal("the definition snapshot must keep the annotations")
	}
}

// nanNode emits a value that cannot be stored.
type nanNode struct{}

func (nanNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Outputs: map[string]any{"total": 10.0, "stats": map[string]any{"ratio": math.NaN()}}}, nil
}

// One NaN in one output must fail that node, not make the whole execution
// record impossible to save.
func TestExecutor_UnstorableOutputFailsTheNode(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"nan": nanNode{}, "echo": echoNode{}})
	wf := &wftypes.Workflow{
		ID: "wf-nan",
		Nodes: []wftypes.Node{
			{ID: "calc", Type: "nan"},
			{ID: "after", Type: "echo"},
		},
		Edges: []wftypes.Edge{{Source: "calc", Target: "after", SourceOutput: "stats", TargetInput: "stats"}},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	calc := byID["calc"]
	if exec.Status != wftypes.StatusError || calc.ErrorCode != wftypes.NodeErrInvalidOutput {
		t.Fatalf("status = %s code=%s", exec.Status, calc.ErrorCode)
	}
	if !strings.Contains(calc.Error, `"stats.ratio"`) || calc.Outputs != nil || calc.Items != nil {
		t.Fatalf("calc = %q outputs=%#v", calc.Error, calc.Outputs)
	}
	if byID["after"].Status != wftypes.StatusSkipped {
		t.Fatalf("after = %+v", byID["after"])
	}
}

func TestExecutor_InvalidNodeSettingsFailTheNode(t *testing.T) {
	for _, metadata := range []map[string]string{
		{"timeoutMs": "soon"},
		{"timeoutMs": "5"},
		{"timeoutMs": "999999999"},
		{"onItemError": "ignore"},
		{"inputPort": "-1"},
	} {
		reg := testRegistry(map[string]nodes.ExecutableNode{"echo": echoNode{}})
		wf := &wftypes.Workflow{ID: "wf-settings", Nodes: []wftypes.Node{{ID: "n", Type: "echo", Metadata: metadata}}}
		exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
		if exec.Status != wftypes.StatusError || byID["n"].ErrorCode != wftypes.NodeErrInvalidSettings {
			t.Fatalf("metadata %v: status = %s code=%s", metadata, exec.Status, byID["n"].ErrorCode)
		}
	}
}

func TestParseNodeSettings(t *testing.T) {
	policy := wftypes.DefaultRunPolicy()
	settings, err := ParseNodeSettings(map[string]string{
		"timeoutMs": "1500", "executePerItem": "true", "onItemError": "stop", "inputPort": "2", "continueOnError": "true",
	}, policy)
	want := NodeSettings{Timeout: 1500 * time.Millisecond, PerItem: true, StopOnItemError: true, InputPort: 2}
	if err != nil || settings != want {
		t.Fatalf("settings = %+v, %v", settings, err)
	}
	if settings, err := ParseNodeSettings(nil, policy); err != nil || settings != (NodeSettings{}) {
		t.Fatalf("no metadata = %+v, %v", settings, err)
	}
	_, err = ParseNodeSettings(map[string]string{"timeoutMs": "999999999"}, policy)
	var settingErr *SettingError
	ok := errors.As(err, &settingErr)
	if !ok || settingErr.Key != "timeoutMs" || !strings.Contains(err.Error(), "600000") {
		t.Fatalf("out-of-range timeout: %v", err)
	}
}

// recordingObserver notes every callback.
type recordingObserver struct {
	events []string
	runs   map[string]bool
	final  *wftypes.WorkflowExecution
}

func (o *recordingObserver) RunStarted(_ context.Context, run RunInfo, plan []string) {
	o.events = append(o.events, "plan:"+strings.Join(plan, ","))
	o.runs[run.ExecutionID] = true
}

func (o *recordingObserver) NodeStarted(_ context.Context, run RunInfo, nodeID string) {
	o.events = append(o.events, "start:"+nodeID)
	o.runs[run.ExecutionID] = true
}

func (o *recordingObserver) NodeFinished(ctx context.Context, run RunInfo, node wftypes.NodeExecution) {
	if ctx.Err() != nil {
		o.events = append(o.events, "cancelled-context")
	}
	o.events = append(o.events, "finish:"+node.NodeID+":"+node.Status)
	o.runs[run.ExecutionID] = true
}

func (o *recordingObserver) RunFinished(ctx context.Context, run RunInfo, exec *wftypes.WorkflowExecution) {
	if ctx.Err() != nil {
		o.events = append(o.events, "cancelled-context")
	}
	o.events = append(o.events, "run:"+exec.Status)
	o.runs[run.ExecutionID] = true
	o.final = exec
}

// The observer hears the plan first and then about every node record in
// order, with the id the run is stored under, and its context outlives the
// run's cancellation.
func TestExecutor_RunObserver(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"cond":  constNode{outputs: map[string]any{"true": true}},
		"echo":  echoNode{},
		"block": blockingNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-observed", TenantID: "ten-1", CompanyID: "co-1",
		Nodes: []wftypes.Node{
			{ID: "cond", Type: "cond"},
			{ID: "yes", Type: "echo"},
			{ID: "no", Type: "echo"},
			{ID: "stuck", Type: "block"},
			{ID: "never", Type: "echo"},
		},
		Edges: []wftypes.Edge{
			{Source: "cond", Target: "yes", SourceOutput: "true"},
			{Source: "cond", Target: "no", SourceOutput: "false"},
			{Source: "yes", Target: "stuck"},
			{Source: "stuck", Target: "never"},
		},
	}
	observer := &recordingObserver{runs: map[string]bool{}}
	e := NewExecutor(reg, nil)
	e.policy.RunTimeout = 100 * time.Millisecond
	ctx := WithRunOptions(context.Background(), RunOptions{ExecutionID: "exec-123", Observer: observer})
	exec, _ := mustExecute(t, e, ctx, wf)

	want := []string{
		"plan:cond,yes,no,stuck,never",
		"start:cond", "finish:cond:completed",
		"start:yes", "finish:yes:completed",
		"finish:no:skipped",
		"start:stuck", "finish:stuck:error",
		"finish:never:skipped",
		"run:error",
	}
	if !reflect.DeepEqual(observer.events, want) {
		t.Fatalf("events = %v\nwant     %v", observer.events, want)
	}
	if exec.ID != "exec-123" || !reflect.DeepEqual(observer.runs, map[string]bool{"exec-123": true}) || observer.final != exec {
		t.Fatalf("exec.ID = %q, observer saw %v", exec.ID, observer.runs)
	}
}

type panickingObserver struct{ NoopRunObserver }

func (panickingObserver) NodeFinished(context.Context, RunInfo, wftypes.NodeExecution) {
	panic("observer bug")
}

func TestExecutor_ObserverPanicDoesNotBreakTheRun(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"echo": echoNode{}})
	ctx := WithRunOptions(context.Background(), RunOptions{Observer: panickingObserver{}})
	wf := &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{{ID: "a", Type: "echo"}, {ID: "b", Type: "echo"}}}
	exec, _ := mustExecute(t, NewExecutor(reg, nil), ctx, wf)
	if exec.Status != wftypes.StatusCompleted || len(exec.NodeExecutions) != 2 {
		t.Fatalf("status = %s, %d node records", exec.Status, len(exec.NodeExecutions))
	}
}

// Without options the executor names the run itself.
func TestExecutor_GeneratesAnExecutionID(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"echo": echoNode{}})
	wf := &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{{ID: "a", Type: "echo"}}}
	first, _ := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	second, _ := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if first.ID == "" || first.ID == second.ID {
		t.Fatalf("ids = %q, %q", first.ID, second.ID)
	}
}

// nestedRunNode starts a run of its own on the context it was given, the way
// an ERP service called from a node evaluates a logic graph.
type nestedRunNode struct {
	reg   *nodes.Registry
	inner **wftypes.WorkflowExecution
}

func (n nestedRunNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	wf := &wftypes.Workflow{ID: "wf-inner", Nodes: []wftypes.Node{
		{ID: "inner-a", Type: "echo", Inputs: []wftypes.Parameter{input("id", "{{ execution.id }}"), input("mode", "{{ execution.mode }}")}},
	}}
	exec, err := NewExecutor(n.reg, nil).Execute(nc.Ctx, wf)
	*n.inner = exec
	return nodes.NodeResult{Outputs: map[string]any{"ok": true}}, err
}

// RunOptions describe one run. A run a node starts on its own context is a
// different run: it must get its own id and mode, and the outer observer must
// hear nothing of it, least of all a second RunFinished.
func TestExecutor_RunOptionsDoNotLeakIntoNestedRuns(t *testing.T) {
	reg := nodes.NewRegistry()
	var inner *wftypes.WorkflowExecution
	reg.MustRegister(nodes.NodeType{ID: "echo", Type: "echo"}, func() nodes.ExecutableNode { return echoNode{} })
	reg.MustRegister(nodes.NodeType{ID: "nested", Type: "nested"}, func() nodes.ExecutableNode { return nestedRunNode{reg: reg, inner: &inner} })
	observer := &recordingObserver{runs: map[string]bool{}}
	ctx := WithRunOptions(context.Background(), RunOptions{ExecutionID: "outer-1", Mode: wftypes.ExecutionModeSchedule, Observer: observer})
	wf := &wftypes.Workflow{ID: "wf-outer", Nodes: []wftypes.Node{
		{ID: "outer-a", Type: "nested"},
		{ID: "outer-b", Type: "echo", Inputs: []wftypes.Parameter{input("id", "{{ execution.id }}"), input("mode", "{{ execution.mode }}")}},
	}, Edges: []wftypes.Edge{{Source: "outer-a", Target: "outer-b"}}}

	exec, byID := mustExecute(t, NewExecutor(reg, nil), ctx, wf)
	if exec.ID != "outer-1" || byID["outer-b"].Outputs["id"] != "outer-1" || byID["outer-b"].Outputs["mode"] != wftypes.ExecutionModeSchedule {
		t.Fatalf("outer run lost its options: id=%q outer-b=%#v", exec.ID, byID["outer-b"].Outputs)
	}
	if inner == nil || inner.Status != wftypes.StatusCompleted {
		t.Fatalf("nested run = %+v", inner)
	}
	if inner.ID == "" || inner.ID == exec.ID {
		t.Fatalf("nested run id = %q, outer id = %q: the nested run must have its own", inner.ID, exec.ID)
	}
	nested := inner.NodeExecutions[0].Outputs
	if nested["id"] != inner.ID || nested["mode"] != wftypes.ExecutionModeManual {
		t.Fatalf("nested run templates = %#v, want its own id and the default mode", nested)
	}
	want := []string{
		"plan:outer-a,outer-b",
		"start:outer-a", "finish:outer-a:completed",
		"start:outer-b", "finish:outer-b:completed",
		"run:completed",
	}
	if !reflect.DeepEqual(observer.events, want) || !reflect.DeepEqual(observer.runs, map[string]bool{"outer-1": true}) {
		t.Fatalf("observer events = %v (runs %v)\nwant            %v", observer.events, observer.runs, want)
	}
}

// A test step runs with the environment of the caller's scope (company
// secrets), not with the executor's bare default.
func TestExecuteNode_UsesTheRequestEnvironment(t *testing.T) {
	ran := false
	reg := testRegistry(map[string]nodes.ExecutableNode{"secrets": secretsNode{ran: &ran}})
	wf := &wftypes.Workflow{Nodes: []wftypes.Node{{ID: "n", Type: "secrets", Inputs: []wftypes.Parameter{input("region", "{{ env.region }}")}}}}
	env := nodes.Env{Secrets: map[string]string{"API_KEY": "company-secret"}, Parameters: map[string]any{"region": "eu"}}
	ne, err := NewExecutor(reg, nodes.Env{}).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "n", Env: &env})
	if err != nil {
		t.Fatal(err)
	}
	if ne.Status != wftypes.StatusCompleted || ne.Outputs["API_KEY"] != "company-secret" || ne.Inputs["region"] != "eu" {
		t.Fatalf("node = %+v", ne)
	}
}

// A single-node run shares the full run's runner: a panic is contained and a
// missing required input is a node error.
func TestExecuteNode_SharesTheRunSemantics(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "boom", Type: "boom"}, func() nodes.ExecutableNode { return panicNode{} })
	reg.MustRegister(nodes.NodeType{ID: "needs", Type: "needs", Inputs: []nodes.Parameter{{Name: "must", Required: true}}},
		func() nodes.ExecutableNode { return echoNode{} })
	wf := &wftypes.Workflow{Nodes: []wftypes.Node{
		{ID: "p", Type: "boom"}, {ID: "r", Type: "needs"}, {ID: "g", Type: "ghost"},
		{ID: "d", Type: "needs", Inputs: []wftypes.Parameter{input("must", wftypes.Opaque{Value: "{{ kept as data }}"})}},
	}}
	e := NewExecutor(reg, nil)

	ne, err := e.ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "p"})
	if err != nil || ne.ErrorCode != wftypes.NodeErrPanicked {
		t.Fatalf("panic: %v / %+v", err, ne)
	}
	ne, err = e.ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "r"})
	if err != nil || ne.ErrorCode != wftypes.NodeErrRequiredInput || ne.ErrorParams["input"] != "must" {
		t.Fatalf("required input: %v / %+v", err, ne)
	}
	ne, err = e.ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "r", Inputs: map[string]any{"must": "{{ 1 + 2 }}"}})
	if err != nil || ne.Status != wftypes.StatusCompleted || ne.Outputs["must"] != 3.0 {
		t.Fatalf("edited inputs: %v / %+v", err, ne)
	}
	if _, err := e.ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "ghost"}); err == nil {
		t.Fatal("an unknown node id must be refused")
	}
	ne, err = e.ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "g"})
	if err != nil || ne.ErrorCode != wftypes.NodeErrUnknownType {
		t.Fatalf("unknown node type: %v / %+v", err, ne)
	}
	ne, err = e.ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "d"})
	if err != nil || ne.Outputs["must"] != "{{ kept as data }}" {
		t.Fatalf("data input: %v / %+v", err, ne)
	}
}
