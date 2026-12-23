package logic

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

type stubEdgeFunctionRunner struct {
	liveCalled bool
	testCalled bool
	lastName   string
	lastInput  map[string]any
	liveRes    nodes.EdgeFunctionResult
	testRes    nodes.EdgeFunctionResult
	err        error
}

func (s *stubEdgeFunctionRunner) InvokeEdgeFunction(_ context.Context, name string, payload map[string]any) (nodes.EdgeFunctionResult, error) {
	s.liveCalled = true
	s.lastName = name
	s.lastInput = payload
	return s.liveRes, s.err
}

func (s *stubEdgeFunctionRunner) InvokeEdgeFunctionForTest(_ context.Context, name string, payload map[string]any) (nodes.EdgeFunctionResult, error) {
	s.testCalled = true
	s.lastName = name
	s.lastInput = payload
	return s.testRes, s.err
}

func TestEdgeFunctionNode_LiveExecutionAndTrace(t *testing.T) {
	runner := &stubEdgeFunctionRunner{
		liveRes: nodes.EdgeFunctionResult{
			Result:       map[string]any{"score": 92},
			FunctionID:   "fn-1",
			FunctionName: "score_order",
			ScriptSHA256: "abc123",
			Source:       "published",
		},
	}
	res, err := (EdgeFunctionNode{}).Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: nodes.Env{
			EdgeFunctions: runner,
			ERPTrigger: &nodes.ERPTriggerData{
				Payload: map[string]any{"order_id": "ord-9"},
			},
		},
		Inputs: map[string]any{"functionName": "score_order"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected node error: %s", res.Error)
	}
	if !runner.liveCalled || runner.testCalled {
		t.Fatalf("expected live runner only; live=%v test=%v", runner.liveCalled, runner.testCalled)
	}
	if runner.lastInput["order_id"] != "ord-9" {
		t.Fatalf("expected event payload fallback, got %#v", runner.lastInput)
	}
	if res.Outputs["functionId"] != "fn-1" || res.Outputs["scriptSha256"] != "abc123" || res.Outputs["source"] != "published" {
		t.Fatalf("unexpected provenance outputs: %#v", res.Outputs)
	}
	trace, ok := res.Outputs["trace"].(map[string]any)
	if !ok || trace["scriptSha256"] != "abc123" || trace["functionName"] != "score_order" {
		t.Fatalf("unexpected trace: %#v", res.Outputs["trace"])
	}
}

func TestEdgeFunctionNode_TestRunUsesDraftRunner(t *testing.T) {
	runner := &stubEdgeFunctionRunner{
		testRes: nodes.EdgeFunctionResult{
			Result:       map[string]any{"ok": true},
			FunctionID:   "fn-draft",
			FunctionName: "draft_fn",
			ScriptSHA256: "def456",
			Source:       "draft",
		},
	}
	res, err := (EdgeFunctionNode{}).Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: nodes.Env{EdgeFunctions: runner, TestRun: true},
		Inputs: map[string]any{
			"functionName": "draft_fn",
			"payload":      map[string]any{"amount": 50},
		},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("unexpected error: err=%v nodeErr=%s", err, res.Error)
	}
	if !runner.testCalled || runner.liveCalled {
		t.Fatalf("expected test runner only; live=%v test=%v", runner.liveCalled, runner.testCalled)
	}
	if res.Outputs["source"] != "draft" {
		t.Fatalf("source = %#v, want draft", res.Outputs["source"])
	}
}

func TestEdgeFunctionNode_Errors(t *testing.T) {
	t.Run("missing name", func(t *testing.T) {
		res, _ := (EdgeFunctionNode{}).Execute(nodes.NodeContext{Ctx: context.Background()})
		if res.Error == "" {
			t.Fatal("expected error for empty functionName")
		}
	})
	t.Run("unavailable runner", func(t *testing.T) {
		res, _ := (EdgeFunctionNode{}).Execute(nodes.NodeContext{
			Ctx:    context.Background(),
			Env:    nodes.Env{},
			Inputs: map[string]any{"functionName": "fn"},
		})
		if res.Error == "" {
			t.Fatal("expected error when runner is nil")
		}
	})
	t.Run("runner error", func(t *testing.T) {
		runner := &stubEdgeFunctionRunner{err: errors.New("edge function is not active")}
		res, _ := (EdgeFunctionNode{}).Execute(nodes.NodeContext{
			Ctx:    context.Background(),
			Env:    nodes.Env{EdgeFunctions: runner},
			Inputs: map[string]any{"functionName": "fn"},
		})
		if res.Error != "edge function is not active" {
			t.Fatalf("got %q", res.Error)
		}
	})
}
