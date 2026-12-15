package workflow

import "testing"

func TestService_TemplateResolverSvc_Caches(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	first := svc.templateResolverSvc()
	second := svc.templateResolverSvc()
	if first == nil || second == nil {
		t.Fatal("expected template resolver service")
	}
	if first != second {
		t.Fatal("expected cached template resolver service")
	}
}
