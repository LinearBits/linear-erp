package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/flowcontrol"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const delayNodeType = "workflow-delay"

// A delay is a wait the node plans. Its time budget is the delay plus the
// policy margin, as in an automation run; bounded by the node timeout alone, a
// delay longer than that timeout failed the process run as timed out.
func TestAdvanceLogicProcessRun_DelayOutlastsTheNodeTimeout(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("pause", delayNodeType, map[string]any{"delayMs": float64(250)}),
			testNode("out", "logic-output", map[string]any{"result": map[string]any{"done": true}}),
		},
		Edges: []wftypes.Edge{edge("pause", "", "out", "")},
	}
	// The shortest node timeout the policy allows, well under the delay.
	graph.Nodes[0].Metadata["timeoutMs"] = "100"
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)

	started := time.Now()
	run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusCompleted {
		t.Fatalf("a delay longer than the node timeout must complete, got status %q error %q", run.Status, run.Error)
	}
	if waited := time.Since(started); waited < 250*time.Millisecond {
		t.Fatalf("the run finished after %s, before the delay had passed", waited)
	}
}

func TestProcessNodeBudget(t *testing.T) {
	policy := wftypes.DefaultRunPolicy()
	delay := flowcontrol.DelayNode{}
	step := recordTestNode{}
	overLimit := float64(policy.MaxDelay.Milliseconds() + 1)

	for _, tc := range []struct {
		name     string
		instance nodes.ExecutableNode
		metadata map[string]string
		inputs   map[string]any
		want     time.Duration
	}{
		{name: "an ordinary step gets the default node timeout", instance: step, want: policy.NodeTimeout},
		{name: "a step with its own timeout gets it", instance: step, metadata: map[string]string{"timeoutMs": "1500"}, want: 1500 * time.Millisecond},
		{name: "a short delay keeps the default node timeout", instance: delay, inputs: map[string]any{"delayMs": float64(1000)}, want: policy.NodeTimeout},
		{
			name: "a delay longer than the node timeout gets its wait plus the margin", instance: delay,
			inputs: map[string]any{"delayMs": float64(150000)}, want: 150*time.Second + policy.DelayMargin,
		},
		{
			name: "the longest delay a run holds fits its budget", instance: delay,
			inputs: map[string]any{"delayMs": float64(policy.MaxInlineDelay.Milliseconds())}, want: policy.MaxInlineDelay + policy.DelayMargin,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := processNodeBudget(wftypes.Node{ID: "n", Metadata: tc.metadata}, tc.instance, tc.inputs)
			if err != nil || got != tc.want {
				t.Fatalf("budget = %v, %v; want %v", got, err, tc.want)
			}
		})
	}

	t.Run("a delay longer than the policy allows fails the step", func(t *testing.T) {
		_, err := processNodeBudget(wftypes.Node{ID: "n"}, delay, map[string]any{"delayMs": overLimit})
		var limit *wftypes.DelayLimitError
		if !errors.As(err, &limit) {
			t.Fatalf("err = %v, want a delay limit error", err)
		}
	})
	t.Run("a timeout setting the policy does not allow fails the step", func(t *testing.T) {
		if _, err := processNodeBudget(wftypes.Node{ID: "n", Metadata: map[string]string{"timeoutMs": "soon"}}, step, nil); err == nil {
			t.Fatal("an unreadable timeoutMs must be an error, not the default timeout")
		}
	})
}
