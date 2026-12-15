package workflow

import (
	"testing"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestServiceDelegate_CountAndListWorkflows(t *testing.T) {
	pool := &delegateWorkflowPool{count: 3}
	svc := newDelegateTestHandler(t, pool).svc()
	ctx := extendedDelegateCtx()

	n, err := svc.CountWorkflows(ctx)
	if err != nil || n != 3 {
		t.Fatalf("CountWorkflows: n=%d err=%v", n, err)
	}

	items, err := svc.ListWorkflows(ctx, 1, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListWorkflows: len=%d err=%v", len(items), err)
	}
	if items[0].Name != "Demo Flow" {
		t.Fatalf("got %+v", items[0])
	}
}

func TestServiceDelegate_GetWorkflow(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{count: 1}).svc()
	ctx := extendedDelegateCtx()
	wf, err := svc.GetWorkflow(ctx, "wf-1")
	if err != nil || wf == nil || wf.ID != "wf-1" {
		t.Fatalf("GetWorkflow: %+v err=%v", wf, err)
	}
}

func TestServiceDelegate_PreviewExpression(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	ctx := extendedDelegateCtx()
	res, err := svc.PreviewExpression(ctx, wftypes.ExpressionPreviewRequest{
		Expression: "1 + 1",
		Context:    map[string]any{},
	})
	if err != nil {
		t.Fatalf("PreviewExpression: %v", err)
	}
	if res == nil {
		t.Fatal("expected result")
	}
}

func TestWorkflowRepoAdapter_CountWorkflows(t *testing.T) {
	pool := &delegateWorkflowPool{count: 7}
	repo := NewRepository(pool)
	adapter := newWorkflowRepoAdapter(repo, nil).(*workflowRepoAdapter)
	ctx := extendedDelegateCtx()
	n, err := adapter.CountWorkflows(ctx)
	if err != nil || n != 7 {
		t.Fatalf("adapter count=%d err=%v", n, err)
	}
}

func TestCloneSliceViaJSON_Secrets(t *testing.T) {
	in := []Secret{{ID: "s1", Name: "n1"}}
	out, err := cloneSliceViaJSON[Secret, workflowsvc.Secret](in)
	if err != nil || len(out) != 1 || out[0].ID != "s1" {
		t.Fatalf("cloneSliceViaJSON: out=%+v err=%v", out, err)
	}
}

func TestCloneViaJSON_Workflow(t *testing.T) {
	in := wftypes.Workflow{ID: "wf-1", Name: "Test"}
	out, err := cloneViaJSON[wftypes.Workflow, wftypes.Workflow](in)
	if err != nil || out.ID != "wf-1" {
		t.Fatalf("cloneViaJSON: %+v err=%v", out, err)
	}
}

func TestNormalizeWorkflowTags_Delegate(t *testing.T) {
	got := normalizeWorkflowTags([]string{" a ", "", "b"})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v", got)
	}
}
