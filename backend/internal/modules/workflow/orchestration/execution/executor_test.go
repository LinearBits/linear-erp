package execution

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type passNode struct{}

func (passNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Outputs: map[string]any{"out": nc.Inputs["in"]}}, nil
}

func TestResolveWorkflowScopePrefersContextWhenWorkflowFieldsEmpty(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-from-ctx",
		CompanyID: "company-from-ctx",
	})
	wf := &wftypes.Workflow{ID: "wf-sched"}
	gotTenant, gotCompany := resolveWorkflowScope(ctx, wf)
	if gotTenant != "tenant-from-ctx" || gotCompany != "company-from-ctx" {
		t.Fatalf("scope = (%q, %q), want (tenant-from-ctx, company-from-ctx)", gotTenant, gotCompany)
	}
}

func TestExecutorUsesContextTenant(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "11111111-1111-4111-8111-111111111111",
		CompanyID: "22222222-2222-4222-8222-222222222222",
	})
	wf := &wftypes.Workflow{
		ID:    "wf-scheduled",
		Nodes: []wftypes.Node{{ID: "a", Type: "pass", Outputs: []wftypes.Parameter{{Name: "out"}}}},
	}
	exec, err := NewExecutor(reg, nil).Execute(ctx, wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.TenantID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("exec.TenantID = %q, want tenant from context", exec.TenantID)
	}
	if exec.CompanyID != "22222222-2222-4222-8222-222222222222" {
		t.Fatalf("exec.CompanyID = %q, want company from context", exec.CompanyID)
	}
}

func TestExecutorTopologicalThreading(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })

	wf := &wftypes.Workflow{
		ID: "wf1",
		Nodes: []wftypes.Node{
			{ID: "b", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in"}}, Outputs: []wftypes.Parameter{{Name: "out"}}},
			{ID: "a", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in", Value: "hello"}}, Outputs: []wftypes.Parameter{{Name: "out"}}},
		},
		Edges: []wftypes.Edge{
			{Source: "a", Target: "b", SourceOutput: "out", TargetInput: "in"},
		},
	}

	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s, want completed; err=%s", exec.Status, exec.Error)
	}
	if len(exec.NodeExecutions) != 2 {
		t.Fatalf("got %d node execs, want 2", len(exec.NodeExecutions))
	}
	if exec.NodeExecutions[0].NodeID != "a" || exec.NodeExecutions[1].NodeID != "b" {
		t.Fatalf("topo order wrong: %v",
			[]string{exec.NodeExecutions[0].NodeID, exec.NodeExecutions[1].NodeID})
	}
	if got := exec.NodeExecutions[1].Outputs["out"]; got != "hello" {
		t.Fatalf("threaded output = %v, want hello", got)
	}
}

func TestExecutorExpressionsUseLatestExecutedOutput(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })
	wf := &wftypes.Workflow{
		ID: "wf-output-order",
		Nodes: []wftypes.Node{
			{ID: "c", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in", Value: "{{ json.out }}"}}},
			{ID: "b", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in", Value: "second"}}},
			{ID: "a", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in", Value: "first"}}},
		},
		Edges: []wftypes.Edge{{Source: "a", Target: "b"}, {Source: "b", Target: "c"}},
	}
	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil || exec.Status != wftypes.StatusCompleted {
		t.Fatalf("workflow failed: execution=%+v err=%v", exec, err)
	}
	if got := exec.NodeExecutions[2].Outputs["out"]; got != "second" {
		t.Fatalf("latest output was not used: %v", got)
	}
}

func TestExecutorCycleDetected(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })
	wf := &wftypes.Workflow{
		ID: "wf2",
		Nodes: []wftypes.Node{
			{ID: "a", Type: "pass"},
			{ID: "b", Type: "pass"},
		},
		Edges: []wftypes.Edge{
			{Source: "a", Target: "b", SourceOutput: "out", TargetInput: "in"},
			{Source: "b", Target: "a", SourceOutput: "out", TargetInput: "in"},
		},
	}
	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err == nil {
		t.Fatal("expected cycle error")
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("status = %s, want error", exec.Status)
	}
}

type forkNode struct{}

func (forkNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	if nc.Inputs["pick"] == "hi" {
		return nodes.NodeResult{Outputs: map[string]any{"hi": nc.Inputs["in"]}}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"lo": nc.Inputs["in"]}}, nil
}

func TestExecutorBranchSkipping(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "fork", Type: "fork"}, func() nodes.ExecutableNode { return forkNode{} })
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })

	wf := &wftypes.Workflow{
		ID: "wf-skip",
		Nodes: []wftypes.Node{
			{ID: "f", Type: "fork", Inputs: []wftypes.Parameter{{Name: "in", Value: "x"}, {Name: "pick", Value: "hi"}}},
			{ID: "onhi", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in"}}, Outputs: []wftypes.Parameter{{Name: "out"}}},
			{ID: "onlo", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in"}}, Outputs: []wftypes.Parameter{{Name: "out"}}},
		},
		Edges: []wftypes.Edge{
			{Source: "f", Target: "onhi", SourceOutput: "hi", TargetInput: "in"},
			{Source: "f", Target: "onlo", SourceOutput: "lo", TargetInput: "in"},
		},
	}
	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s, want completed", exec.Status)
	}
	byID := map[string]string{}
	for _, ne := range exec.NodeExecutions {
		byID[ne.NodeID] = ne.Status
	}
	if byID["onhi"] != wftypes.StatusCompleted {
		t.Fatalf("onhi status = %s, want completed", byID["onhi"])
	}
	if byID["onlo"] != wftypes.StatusSkipped {
		t.Fatalf("onlo status = %s, want skipped", byID["onlo"])
	}
}

func TestExecutorUnknownNodeType(t *testing.T) {
	reg := nodes.NewRegistry()
	wf := &wftypes.Workflow{ID: "wf3", Nodes: []wftypes.Node{{ID: "a", Type: "nope"}}}
	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("status = %s, want error", exec.Status)
	}
}
