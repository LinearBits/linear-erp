package workflow

import "testing"

func TestService_DecisionTableSvc_Caches(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	first := svc.decisionTableSvc()
	second := svc.decisionTableSvc()
	if first == nil || second == nil {
		t.Fatal("expected decision table service")
	}
	if first != second {
		t.Fatal("expected cached decision table service")
	}
}
