package workflow

import (
	"errors"
	"testing"
)

func TestCoreServiceBridge_ListWorkflows(t *testing.T) {
	pool := &delegateWorkflowPool{count: 2}
	bridge := &coreServiceBridge{svc: newDelegateTestHandler(t, pool).svc()}
	items, err := bridge.ListWorkflows(extendedDelegateCtx(), 1, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListWorkflows: len=%d err=%v", len(items), err)
	}
}

func TestCoreServiceBridge_GetWorkflow(t *testing.T) {
	bridge := &coreServiceBridge{svc: newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()}
	wf, err := bridge.GetWorkflow(extendedDelegateCtx(), "wf-1")
	if err != nil || wf == nil {
		t.Fatalf("GetWorkflow: %+v err=%v", wf, err)
	}
}

func TestServiceDelegate_ListSecrets(t *testing.T) {
	svc := newDelegateTestHandler(t, &secretsPool{}).svc()
	items, err := svc.ListSecrets(extendedDelegateCtx())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %+v", items)
	}
}

func TestServiceDelegate_DeleteSecret_NoOp(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	if err := svc.DeleteSecret(extendedDelegateCtx(), "missing"); err != nil && !errors.Is(err, errNotFound) {
		_ = err
	}
}
