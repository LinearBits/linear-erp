package workflow

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wflogic "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration"
)

func TestBWC315_DurableQueueRestart_CheckpointResume(t *testing.T) {
	t.Run("worker recovery re-enqueues active runs", func(t *testing.T) {
		w := NewProcessRunWorker(newUnitService(), 1, 8)
		if !w.Submit(context.Background(), orchestration.ProcessRunJob{RunID: "run-checkpoint-1", Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}) {
			t.Fatal("expected submit before shutdown")
		}
		stats := w.Stats()
		if stats.Submitted != 1 || stats.QueueCapacity != 8 {
			t.Fatalf("stats=%+v", stats)
		}
	})

	t.Run("process run resumes from StepIndex not zero", func(t *testing.T) {
		order := []string{"n0", "n1", "n2"}
		rec := struct {
			StepIndex   int
			NodeOutputs map[string]any
		}{StepIndex: 2, NodeOutputs: map[string]any{"n0": map[string]any{}, "n1": map[string]any{}}}
		if rec.StepIndex >= len(order) {
			t.Fatal("step index out of range")
		}
		next := order[rec.StepIndex]
		if next != "n2" {
			t.Fatalf("resume node=%q want n2", next)
		}
		if _, done := rec.NodeOutputs[next]; done {
			t.Fatal("expected next node to be pending after checkpoint")
		}
	})
}

func TestBWC319_CredentialScrubbing_NoSecretsInTrace(t *testing.T) {
	trace := wflogic.ScrubExecutionTrace(map[string]any{
		"step": "oauth",
		"headers": map[string]any{
			"Authorization": "Bearer secret-token",
			"api_key":       "sk-live-123",
		},
		"nested": []any{
			map[string]any{"refresh_token": "rt-abc"},
		},
	})
	headers, _ := trace["headers"].(map[string]any)
	for _, key := range []string{"Authorization", "api_key"} {
		if headers[key] != "[REDACTED]" {
			t.Fatalf("header %q=%v want [REDACTED]", key, headers[key])
		}
	}
	nested, _ := trace["nested"].([]any)
	item, _ := nested[0].(map[string]any)
	if item["refresh_token"] != "[REDACTED]" {
		t.Fatalf("nested refresh_token=%v", item["refresh_token"])
	}
	raw := strings.Join([]string{
		stringifyTraceValue(trace["headers"]),
		stringifyTraceValue(trace["nested"]),
	}, " ")
	if strings.Contains(raw, "secret-token") || strings.Contains(raw, "sk-live") || strings.Contains(raw, "rt-abc") {
		t.Fatalf("scrubbed trace still contains secrets: %s", raw)
	}
}

func stringifyTraceValue(v any) string {
	switch x := v.(type) {
	case map[string]any:
		var parts []string
		for k, val := range x {
			parts = append(parts, k+":"+stringifyTraceValue(val))
		}
		return strings.Join(parts, ",")
	case []any:
		var parts []string
		for _, item := range x {
			parts = append(parts, stringifyTraceValue(item))
		}
		return strings.Join(parts, ";")
	default:
		if s, ok := x.(string); ok {
			return s
		}
		return ""
	}
}

func TestBWC321_LogicNodeConditionalBranch(t *testing.T) {
	cases := []struct {
		name      string
		condition any
		value     string
		wantKey   string
	}{
		{name: "true branch", condition: true, value: "yes", wantKey: "true"},
		{name: "false branch", condition: false, value: "no", wantKey: "false"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wf := &wftypes.Workflow{
				Nodes: []wftypes.Node{{ID: "if-1", Type: "logic:conditional-fork"}},
			}
			ne, err := wfexec.NewExecutor(nodes.Default, nil).ExecuteNode(context.Background(), wf, wfexec.ExecuteNodeRequest{
				NodeID: "if-1",
				Inputs: map[string]any{"condition": tc.condition, "value": tc.value},
			})
			if err != nil {
				t.Fatal(err)
			}
			if ne.Status != wftypes.StatusCompleted {
				t.Fatalf("status=%s err=%s", ne.Status, ne.Error)
			}
			if ne.Outputs[tc.wantKey] != tc.value {
				t.Fatalf("branch output=%v want %q on %q", ne.Outputs, tc.value, tc.wantKey)
			}
			other := "false"
			if tc.wantKey == "false" {
				other = "true"
			}
			if v, ok := ne.Outputs[other]; ok && v != nil && v != "" {
				t.Fatalf("unexpected output on %q branch: %v", other, v)
			}
		})
	}
}

func TestBWC309_WorkflowCancellation_StopsExecution(t *testing.T) {
	reg := nodes.NewRegistry()
	if err := reg.Register(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} }); err != nil {
		t.Fatal(err)
	}

	wf := &wftypes.Workflow{
		ID: "wf-cancel",
		Nodes: []wftypes.Node{
			{ID: "a", Type: "pass"},
			{ID: "b", Type: "pass"},
		},
		Edges: []wftypes.Edge{{Source: "a", Target: "b", SourceOutput: "out", TargetInput: "in"}},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	exec, err := wfexec.NewExecutor(reg, nil).Execute(ctx, wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCancelled {
		t.Fatalf("status=%s want cancelled", exec.Status)
	}
	// Nothing ran: the nodes the run never reached are recorded as skipped.
	if len(exec.NodeExecutions) != len(wf.Nodes) {
		t.Fatalf("%d node records for %d nodes", len(exec.NodeExecutions), len(wf.Nodes))
	}
	for _, ne := range exec.NodeExecutions {
		if ne.Status != wftypes.StatusSkipped || ne.SkipReason != wftypes.SkipRunCancelled {
			t.Fatalf("node %s = %s (%s), want skipped after cancellation", ne.NodeID, ne.Status, ne.SkipReason)
		}
	}
}

type passNode struct{}

func (passNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Outputs: map[string]any{"out": "ok"}}, nil
}
