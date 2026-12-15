package execution

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// stepNode counts how often it ran and returns its inputs plus its name. It
// fails while *fail is set.
type stepNode struct {
	name  string
	calls map[string]int
	fail  *bool
}

func (n stepNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	n.calls[n.name]++
	if n.fail != nil && *n.fail {
		return nodes.NodeResult{Error: n.name + " is down"}, nil
	}
	outputs := maps.Clone(nc.Inputs)
	if outputs == nil {
		outputs = map[string]any{}
	}
	outputs["by"] = n.name
	return nodes.NodeResult{Outputs: outputs}, nil
}

// resumeFixture is a run with a step that can be made to fail:
//
//	t -> a -> b (fails) -> c
//	          b -> d (continueOnError)
//	t -> fork -true-> yes -> join
//	          -false-> no -> join
type resumeFixture struct {
	reg   *nodes.Registry
	wf    *wftypes.Workflow
	calls map[string]int
	bDown bool
}

func newResumeFixture() *resumeFixture {
	f := &resumeFixture{calls: map[string]int{}, reg: nodes.NewRegistry()}
	f.reg.MustRegister(nodes.NodeType{ID: "receive-test", Type: "receive-test", Category: nodes.CategoryTrigger}, func() nodes.ExecutableNode {
		return stepNode{name: "t", calls: f.calls}
	})
	f.reg.MustRegister(nodes.NodeType{ID: "fork", Type: "fork"}, func() nodes.ExecutableNode {
		f.calls["fork"]++
		return constNode{outputs: map[string]any{"true": true}}
	})
	for _, name := range []string{"a", "c", "d", "yes", "no", "join"} {
		f.reg.MustRegister(nodes.NodeType{ID: name, Type: name}, func() nodes.ExecutableNode {
			return stepNode{name: name, calls: f.calls}
		})
	}
	f.reg.MustRegister(nodes.NodeType{ID: "b", Type: "b"}, func() nodes.ExecutableNode {
		return stepNode{name: "b", calls: f.calls, fail: &f.bDown}
	})
	f.wf = &wftypes.Workflow{
		ID: "wf-resume",
		Nodes: []wftypes.Node{
			{ID: "t", Type: "receive-test"},
			{ID: "a", Type: "a", Inputs: []wftypes.Parameter{input("total", 12.5)}},
			{ID: "b", Type: "b"},
			{ID: "c", Type: "c"},
			{ID: "d", Type: "d", Metadata: map[string]string{"continueOnError": "true"}},
			{ID: "fork", Type: "fork"},
			{ID: "yes", Type: "yes"},
			{ID: "no", Type: "no"},
			{ID: "join", Type: "join"},
		},
		Edges: []wftypes.Edge{
			{Source: "t", Target: "a"},
			{Source: "a", Target: "b", SourceOutput: "total", TargetInput: "total"},
			{Source: "b", Target: "c", SourceOutput: "by", TargetInput: "from"},
			{Source: "b", Target: "d"},
			{Source: "t", Target: "fork"},
			{Source: "fork", Target: "yes", SourceOutput: "true"},
			{Source: "fork", Target: "no", SourceOutput: "false"},
			{Source: "yes", Target: "join"},
			{Source: "no", Target: "join"},
		},
	}
	return f
}

// stored returns the node records as a stored run gives them back.
func stored(t *testing.T, exec *wftypes.WorkflowExecution) map[string]wftypes.NodeExecution {
	t.Helper()
	var reloaded []wftypes.NodeExecution
	if err := json.Unmarshal([]byte(mustJSON(t, exec.NodeExecutions)), &reloaded); err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]wftypes.NodeExecution, len(reloaded))
	for _, ne := range reloaded {
		byID[ne.NodeID] = ne
	}
	return byID
}

// A run resumed from an earlier one keeps every step that run completed whose
// inputs cannot have changed, feeds their stored results to the steps after
// them, and executes the rest: the step that failed, the steps skipped
// because of it, and whatever depends on a step that runs again.
func TestExecutor_ResumeKeepsCompletedSteps(t *testing.T) {
	f := newResumeFixture()
	f.bDown = true
	first, firstByID := mustExecute(t, NewExecutor(f.reg, nil), context.Background(), f.wf)
	if first.Status != wftypes.StatusError || firstByID["b"].Status != wftypes.StatusError ||
		firstByID["c"].SkipReason != wftypes.SkipUpstreamFailed || firstByID["d"].Status != wftypes.StatusCompleted ||
		firstByID["no"].SkipReason != wftypes.SkipBranchNotTaken || firstByID["join"].Status != wftypes.StatusCompleted {
		t.Fatalf("first run = %s: %+v", first.Status, firstByID)
	}

	f.bDown = false
	clear(f.calls)
	observer := &recordingObserver{runs: map[string]bool{}}
	ctx := WithRunOptions(context.Background(), RunOptions{
		ExecutionID: "retry-1", Observer: observer,
		Resume: &Resume{ExecutionID: first.ID, Nodes: stored(t, first)},
	})
	second, byID := mustExecute(t, NewExecutor(f.reg, nil), ctx, f.wf)
	if second.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s (%s)", second.Status, second.Error)
	}

	// b failed, c was skipped because of it and d ran on its failure: all
	// three run now. Everything else is kept.
	if want := map[string]int{"b": 1, "c": 1, "d": 1}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("executed = %v, want %v", f.calls, want)
	}
	for _, id := range []string{"t", "a", "fork", "yes", "join"} {
		kept := byID[id]
		if kept.Status != wftypes.StatusCompleted || kept.ReusedFrom != first.ID {
			t.Fatalf("%s = %s reusedFrom=%q", id, kept.Status, kept.ReusedFrom)
		}
		if kept.StartedAt != nil || kept.EndedAt != nil || kept.Attempt != 0 || kept.Usage != 0 {
			t.Fatalf("%s did not run in this run, yet has timing or an attempt: %+v", id, kept)
		}
		if !reflect.DeepEqual(kept.Outputs, stored(t, first)[id].Outputs) {
			t.Fatalf("%s outputs = %#v", id, kept.Outputs)
		}
	}
	for _, id := range []string{"b", "c", "d"} {
		if ran := byID[id]; ran.Status != wftypes.StatusCompleted || ran.ReusedFrom != "" || ran.StartedAt == nil {
			t.Fatalf("%s = %+v", id, ran)
		}
	}
	// The stored result of a reached b through the edge, and b's new result reached c.
	if byID["b"].Inputs["total"] != 12.5 || byID["c"].Inputs["from"] != "b" {
		t.Fatalf("b inputs = %#v, c inputs = %#v", byID["b"].Inputs, byID["c"].Inputs)
	}
	if no := byID["no"]; no.Status != wftypes.StatusSkipped || no.SkipReason != wftypes.SkipBranchNotTaken {
		t.Fatalf("no = %+v", no)
	}

	wantEvents := []string{
		"plan:t,a,fork,b,yes,no,c,d,join",
		"finish:t:completed", "finish:a:completed", "finish:fork:completed",
		"start:b", "finish:b:completed",
		"finish:yes:completed", "finish:no:skipped",
		"start:c", "finish:c:completed",
		"start:d", "finish:d:completed",
		"finish:join:completed",
		"run:completed",
	}
	if !reflect.DeepEqual(observer.events, wantEvents) {
		t.Fatalf("events = %v\nwant     %v", observer.events, wantEvents)
	}
}

// A step that completed in the earlier run but is not among the records the
// caller hands over (the caller found it changed) runs again, and so does
// everything after it.
func TestExecutor_ResumeRunsWhatTheCallerLeftOut(t *testing.T) {
	f := newResumeFixture()
	first, _ := mustExecute(t, NewExecutor(f.reg, nil), context.Background(), f.wf)
	if first.Status != wftypes.StatusCompleted {
		t.Fatalf("first run = %s (%s)", first.Status, first.Error)
	}
	records := stored(t, first)
	delete(records, "a")
	clear(f.calls)
	ctx := WithRunOptions(context.Background(), RunOptions{Resume: &Resume{ExecutionID: first.ID, Nodes: records}})
	second, byID := mustExecute(t, NewExecutor(f.reg, nil), ctx, f.wf)
	if second.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s (%s)", second.Status, second.Error)
	}
	if want := map[string]int{"a": 1, "b": 1, "c": 1, "d": 1}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("executed = %v, want %v", f.calls, want)
	}
	if byID["t"].ReusedFrom != first.ID || byID["join"].ReusedFrom != first.ID || byID["a"].ReusedFrom != "" {
		t.Fatalf("t=%q join=%q a=%q", byID["t"].ReusedFrom, byID["join"].ReusedFrom, byID["a"].ReusedFrom)
	}
}

// A step is kept only when nothing upstream of it runs again, however far
// upstream: its templates read every step before it, not only the ones wired
// straight into it.
//
//	t -> a (down at first) -"false"-> b [-> b2] -> c
//	t -> d --------------------------------------> c    c reads a's status
//
// While a is down, b is skipped because of it and c runs on d alone, reading
// nothing from a. In the retry a works and takes its other branch, so b is
// skipped again. Reuse used to look only at the steps wired into c (b: skipped
// as before, d: kept) and kept c with what it had read while a was down: a
// completed run with a result no run of the workflow produces.
func TestExecutor_ResumeRunsAStepAgainWhenAStepUpstreamOfItRanAgain(t *testing.T) {
	for _, tc := range []struct {
		name string
		// reads is the template c reads a's status with.
		reads string
		// between are the steps on the way from a to c, skipped in both runs.
		between []string
	}{
		{"read by node id, past one skipped step", `{{ node["a"].outputs.status }}`, []string{"b"}},
		{"read as a bare key, past one skipped step", `{{ json.status }}`, []string{"b"}},
		{"read by node id, past two skipped steps", `{{ node["a"].outputs.status }}`, []string{"b", "b2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aDown := true
			calls := map[string]int{}
			reg := nodes.NewRegistry()
			reg.MustRegister(nodes.NodeType{ID: "receive-test", Type: "receive-test", Category: nodes.CategoryTrigger}, func() nodes.ExecutableNode {
				return stepNode{name: "t", calls: calls}
			})
			reg.MustRegister(nodes.NodeType{ID: "a", Type: "a"}, func() nodes.ExecutableNode {
				return stepNode{name: "a", calls: calls, fail: &aDown}
			})
			for _, name := range []string{"b", "b2", "c", "d"} {
				reg.MustRegister(nodes.NodeType{ID: name, Type: name}, func() nodes.ExecutableNode {
					return stepNode{name: name, calls: calls}
				})
			}
			wf := &wftypes.Workflow{
				ID: "wf-resume-upstream",
				Nodes: []wftypes.Node{
					{ID: "t", Type: "receive-test"},
					// Once it works, a emits "true" and never "false".
					{ID: "a", Type: "a", Inputs: []wftypes.Parameter{input("true", true), input("status", "approved")}},
					{ID: "d", Type: "d"},
					{ID: "c", Type: "c", Inputs: []wftypes.Parameter{input("seen", tc.reads)}},
				},
				Edges: []wftypes.Edge{{Source: "t", Target: "a"}, {Source: "t", Target: "d"}, {Source: "d", Target: "c"}},
			}
			from, branch := "a", "false"
			for _, id := range tc.between {
				wf.Nodes = append(wf.Nodes, wftypes.Node{ID: id, Type: id})
				wf.Edges = append(wf.Edges, wftypes.Edge{Source: from, Target: id, SourceOutput: branch})
				from, branch = id, ""
			}
			wf.Edges = append(wf.Edges, wftypes.Edge{Source: from, Target: "c"})

			first, firstByID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
			if first.Status != wftypes.StatusError || firstByID["a"].Status != wftypes.StatusError ||
				firstByID["c"].Status != wftypes.StatusCompleted || firstByID["c"].Outputs["seen"] != nil {
				t.Fatalf("first run = %s: a=%s c=%s %v", first.Status, firstByID["a"].Status, firstByID["c"].Status, firstByID["c"].Outputs)
			}
			for _, id := range tc.between {
				if firstByID[id].Status != wftypes.StatusSkipped {
					t.Fatalf("first run: %s = %s, want skipped", id, firstByID[id].Status)
				}
			}

			aDown = false
			_, fromTheStart := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
			clear(calls)
			ctx := WithRunOptions(context.Background(), RunOptions{Resume: &Resume{ExecutionID: first.ID, Nodes: stored(t, first)}})
			second, byID := mustExecute(t, NewExecutor(reg, nil), ctx, wf)
			if second.Status != wftypes.StatusCompleted {
				t.Fatalf("status = %s (%s)", second.Status, second.Error)
			}

			for _, id := range tc.between {
				if byID[id].Status != wftypes.StatusSkipped {
					t.Fatalf("%s = %s, want skipped again", id, byID[id].Status)
				}
			}
			// a failed and c reads it: both run. t and d depend on neither.
			if want := map[string]int{"a": 1, "c": 1}; !reflect.DeepEqual(calls, want) {
				t.Fatalf("executed = %v, want %v", calls, want)
			}
			c := byID["c"]
			if c.ReusedFrom != "" || c.Outputs["seen"] != "approved" || len(c.Warnings) != 0 {
				t.Fatalf("c = reusedFrom %q, outputs %v, warnings %v; want it run again and read a's new result",
					c.ReusedFrom, c.Outputs, c.Warnings)
			}
			if !reflect.DeepEqual(c.Outputs, fromTheStart["c"].Outputs) {
				t.Fatalf("c = %v, a run from the start gives %v", c.Outputs, fromTheStart["c"].Outputs)
			}
			for _, id := range []string{"t", "d"} {
				if byID[id].ReusedFrom != first.ID {
					t.Fatalf("%s was not kept: %+v", id, byID[id])
				}
			}
		})
	}
}

// Without Resume every step runs.
func TestExecutor_RunFromTheStartExecutesEverything(t *testing.T) {
	f := newResumeFixture()
	_, byID := mustExecute(t, NewExecutor(f.reg, nil), context.Background(), f.wf)
	if want := map[string]int{"t": 1, "a": 1, "b": 1, "c": 1, "d": 1, "fork": 1, "yes": 1, "join": 1}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("executed = %v, want %v", f.calls, want)
	}
	for id, ne := range byID {
		if ne.ReusedFrom != "" {
			t.Fatalf("%s claims to be reused", id)
		}
	}
}
