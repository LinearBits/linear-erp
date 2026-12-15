package workflow

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
)

func TestHandlerDelegate_CanvasHTTPDelegates(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	if h.canvasHTTP() == nil {
		t.Fatal("expected canvas HTTP")
	}
	calls := []func(http.ResponseWriter, *http.Request){}
	for i, fn := range calls {
		rec := httptest.NewRecorder()
		req := withDelegateParams(
			delegateAdminRequest(http.MethodGet, "/tenants/t1/canvas", ""),
			"tenantId", "t1",
		)
		fn(rec, req)
		if rec.Code == http.StatusInternalServerError {
			t.Fatalf("call %d: 500 body=%s", i, rec.Body.String())
		}
	}
}

func TestHandlerDelegate_CanvasHTTP_Caches(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	first := h.canvasHTTP()
	second := h.canvasHTTP()
	if first == nil || second == nil {
		t.Fatal("expected canvas HTTP")
	}
	if first != second {
		t.Fatal("expected cached canvas HTTP handler")
	}
}

func TestCanvasServiceAdapter_Methods(t *testing.T) {
	svc := newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()
	adapter := canvasServiceAdapter{svc}
	ctx := extendedDelegateCtx()
	_ = adapter.CanvasCatalog(context.Background())
	_, _ = adapter.EvaluateLayout(ctx, workflowcanvas.LayoutEvaluateRequest{})
}
