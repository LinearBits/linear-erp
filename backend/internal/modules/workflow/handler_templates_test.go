package workflow

import (
	"testing"
)

func TestHandlerTemplateHTTP_Caches(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	first := h.TemplateHTTP()
	second := h.TemplateHTTP()
	if first == nil || second == nil {
		t.Fatal("expected template HTTP")
	}
	if first != second {
		t.Fatal("expected cached template HTTP handler")
	}
}
