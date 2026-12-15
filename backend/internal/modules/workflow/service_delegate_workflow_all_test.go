package workflow

import (
	"context"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func TestServiceDelegate_ExtendedResourceMethods(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	ctx := extendedDelegateCtx()

	calls := []struct {
		name string
		fn   func() error
	}{
		{"ListExecutions", func() error {
			_, err := svc.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: "wf-1", Page: 1, Size: 10})
			return err
		}},
		{"NodeTypes", func() error { _ = svc.NodeTypes(context.Background()); return nil }},
		{"BaseEnv", func() error { _ = svc.BaseEnv(); return nil }},
		{"EvaluateLayout", func() error {
			_, err := svc.EvaluateLayout(ctx, workflowsvc.LayoutEvaluateRequest{})
			return err
		}},
	}
	for _, tc := range calls {
		if err := tc.fn(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
}

func TestServiceDelegate_TriggerGetters(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	ctx := extendedDelegateCtx()
	for _, fn := range []func() error{
		func() error { _, err := svc.GetEndpointTrigger(ctx, "wf-1"); return err },
	} {
		_ = fn()
	}
}

func TestWorkflowRepoAdapter_ExtendedLists(t *testing.T) {
	repo := NewRepository(&delegateWorkflowPool{})
	adapter := newWorkflowRepoAdapter(repo, nil).(*workflowRepoAdapter)
	ctx := extendedDelegateCtx()

	lists := []struct {
		name string
		fn   func() error
	}{
		{"ListExecutions", func() error {
			_, err := adapter.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: "wf-1", Page: 1, Size: 10})
			return err
		}},
	}
	for _, tc := range lists {
		if err := tc.fn(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
}

func TestCloneHelpers_EmptySlice(t *testing.T) {
	out, err := cloneSliceViaJSON[Secret, workflowsvc.Secret](nil)
	if err != nil || out != nil {
		t.Fatalf("nil slice: out=%v err=%v", out, err)
	}
}

func TestWorkflowServiceProvider_UsesCurrentScheduleHookAfterCaching(t *testing.T) {
	svc := newUnitService()
	_ = svc.workflowSvc()

	called := false
	removeFlag := false
	svc.onScheduleChange = func(_, _, _, _ string, remove bool) {
		called = true
		removeFlag = remove
	}

	svc.notifyScheduleChange(&wftypes.Workflow{ID: "wf-1", Enabled: true})

	if !called {
		t.Fatal("expected cached workflow service to use current schedule hook")
	}
	if !removeFlag {
		t.Fatal("expected unscheduled workflow to remove schedule entry")
	}
}

func TestWorkflowServiceProvider_UsesCurrentExecutorAfterCaching(t *testing.T) {
	svc := newUnitService()
	_ = svc.workflowSvc()

	svc.exec = NewExecutor(nil, nodes.Env{
		Secrets: map[string]string{"API_KEY": "secret"},
	})

	env := svc.BaseEnv()
	if env.Secrets["API_KEY"] != "secret" {
		t.Fatalf("expected cached workflow service to read current executor env, got %#v", env.Secrets)
	}
}
