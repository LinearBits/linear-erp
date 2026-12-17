package workflowsvc

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// capturingNodeExecutor records the single-node request the service makes.
type capturingNodeExecutor struct {
	stubGraphExecutor
	wf  *wftypes.Workflow
	req wfexec.ExecuteNodeRequest
}

func (e *capturingNodeExecutor) ExecuteNodeInWorkflow(_ context.Context, wf *wftypes.Workflow, req wfexec.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	e.wf, e.req = wf, req
	return &wftypes.NodeExecution{NodeID: req.NodeID, Status: wftypes.StatusCompleted}, nil
}

// A step test, a saved-node run and the playground must run with the company
// environment of the caller's scope, like a full run. With the executor's
// bare default a node that reads a company secret passes in a run and fails
// when tested on its own.
func TestSingleNodeRunsUseTheScopedEnvironment(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Nodes: []wftypes.Node{{ID: "n1", Type: "fetch"}}}
	exec := &capturingNodeExecutor{}
	svc := New(Config{
		Repo: repo,
		Exec: exec,
		EnvForContext: func(ctx context.Context) nodes.Env {
			return nodes.Env{Secrets: map[string]string{"API_KEY": "secret-of-" + tenant.FromContext(ctx).CompanyID}}
		},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	assertScopedEnv := func(t *testing.T) {
		t.Helper()
		if exec.req.Env == nil || exec.req.Env.Secrets["API_KEY"] != "secret-of-c1" {
			t.Fatalf("the node ran without the company environment: %+v", exec.req.Env)
		}
		if !exec.req.Env.TestRun {
			t.Fatalf("single-node test run must set Env.TestRun = true: %+v", exec.req.Env)
		}
	}

	t.Run("test step", func(t *testing.T) {
		node := wftypes.Node{ID: "draft", Type: "fetch"}
		inputs := map[string]any{"url": "https://example.com/{{ env.region }}"}
		if _, err := svc.ExecuteNode(ctx, wftypes.ExecuteNodeRequest{Node: node, Inputs: inputs}); err != nil {
			t.Fatal(err)
		}
		assertScopedEnv(t)
		if exec.req.NodeID != "draft" || !reflect.DeepEqual(exec.req.Inputs, inputs) || len(exec.wf.Nodes) != 1 {
			t.Fatalf("request = %+v on %+v", exec.req, exec.wf)
		}
	})

	t.Run("saved node", func(t *testing.T) {
		if _, err := svc.RunNode(ctx, "wf-1", wftypes.RunNodeRequest{NodeID: "n1", UsePin: true}); err != nil {
			t.Fatal(err)
		}
		assertScopedEnv(t)
		if exec.req.NodeID != "n1" || !exec.req.UsePin || exec.wf.ID != "wf-1" {
			t.Fatalf("request = %+v on %+v", exec.req, exec.wf)
		}
	})

	t.Run("playground", func(t *testing.T) {
		raw := map[string]any{"text": "{{ kept as data }}"}
		if _, err := svc.ExecuteNodeByType(ctx, "cel-expression", raw); err != nil {
			t.Fatal(err)
		}
		assertScopedEnv(t)
		node := exec.wf.Nodes[0]
		if node.Type != "cel-expression" || exec.req.NodeID != node.ID || exec.req.Inputs != nil {
			t.Fatalf("request = %+v on %+v", exec.req, node)
		}
		// Playground inputs are data: they reach the node opaque.
		if len(node.Inputs) != 1 || node.Inputs[0].Value != (wftypes.Opaque{Value: "{{ kept as data }}"}) {
			t.Fatalf("inputs = %#v", node.Inputs)
		}
	})
}

// The preview answers with what a run would produce: the typed value of a
// sole template, plain-decimal numbers in text, the blank and the warning of a
// field the record does not have, and the error a step would get.
func TestPreviewExpressionMatchesTheRun(t *testing.T) {
	svc := New(Config{})
	sample := map[string]any{"payload": map[string]any{"amount": 1000000.0, "lines": []any{map[string]any{"sku": "A"}}}}
	for _, tc := range []struct {
		expression string
		result     any
		kind       string
	}{
		{"{{ entity.amount }}", 1000000.0, "number"},
		{"Total: {{ entity.amount }}", "Total: 1000000", "string"},
		{"{{ entity.lines }}", []any{map[string]any{"sku": "A"}}, "array"},
		{"Lines: {{ entity.lines }}", `Lines: [{"sku":"A"}]`, "string"},
		{"{{ entity.?missing }}", nil, "null"},
		{"{{ workflow.name }}", "Notify sales", "string"},
	} {
		got, err := svc.PreviewExpression(context.Background(), wftypes.ExpressionPreviewRequest{
			Expression: tc.expression,
			Context:    sample,
			Workflow:   map[string]any{"name": "Notify sales"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got.Error != "" || !reflect.DeepEqual(got.Result, tc.result) || got.Type != tc.kind {
			t.Fatalf("preview(%q) = %#v (%s) error=%q, want %#v (%s)", tc.expression, got.Result, got.Type, got.Error, tc.result, tc.kind)
		}
		if got.Warnings != nil {
			t.Fatalf("preview(%q) warnings = %+v, want none", tc.expression, got.Warnings)
		}
	}

	// A field the sample record does not have is blank with the warning the
	// run would record (it used to be the error that failed the step).
	for expression, want := range map[string]wftypes.ExpressionPreviewResponse{
		"{{ entity.nmae }}": {Type: "null", Warnings: []wftypes.NodeWarning{
			{Code: wftypes.WarnMissingField, Expression: "entity.nmae", Path: "entity.nmae"},
		}},
		"Dear {{ entity.nmae }}": {Result: "Dear ", Type: "string", Warnings: []wftypes.NodeWarning{
			{Code: wftypes.WarnMissingField, Expression: "entity.nmae", Path: "entity.nmae"},
		}},
	} {
		got, err := svc.PreviewExpression(context.Background(), wftypes.ExpressionPreviewRequest{Expression: expression, Context: sample})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(*got, want) {
			t.Fatalf("preview(%q) = %+v, want %+v", expression, *got, want)
		}
	}

	// What is wrong with the expression itself is still an error.
	failed, err := svc.PreviewExpression(context.Background(), wftypes.ExpressionPreviewRequest{Expression: "{{ entty.name }}", Context: sample})
	if err != nil {
		t.Fatal(err)
	}
	if failed.Type != "error" || failed.Error != "expression {{ entty.name }}: undeclared reference to 'entty'" || failed.Warnings != nil {
		t.Fatalf("preview of an unknown variable = %+v", failed)
	}
}

// Upstream outputs are flattened in a fixed order, so one request always
// previews one value: of the nodes that share an output name the lowest node
// id wins, as in a run that has no execution order to go by.
func TestPreviewExpressionIsDeterministic(t *testing.T) {
	svc := New(Config{})
	req := wftypes.ExpressionPreviewRequest{
		Expression: "{{ json.result }}",
		UpstreamOutputs: map[string]map[string]any{
			"a": {"result": "from-a"}, "b": {"result": "from-b"}, "c": {"result": "from-c"},
		},
	}
	for range 30 {
		got, err := svc.PreviewExpression(context.Background(), req)
		if err != nil || got.Result != "from-a" {
			t.Fatalf("preview = %+v, %v", got, err)
		}
	}
}
