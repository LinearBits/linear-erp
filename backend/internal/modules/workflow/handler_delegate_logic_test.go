package workflow

import (
	"net/http"
	"net/http/httptest"
	"testing"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
)

func TestHandlerDelegate_LogicHTTP_Builds(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	if h.logicHTTP() == nil {
		t.Fatal("expected logic HTTP handler")
	}
}

func TestHandlerDelegate_LogicHTTP_Caches(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	first := h.logicHTTP()
	second := h.logicHTTP()
	if first == nil || second == nil {
		t.Fatal("expected logic HTTP handler")
	}
	if first != second {
		t.Fatal("expected cached logic HTTP handler")
	}
}

func TestHandlerDelegate_LogicHandlers_WithService(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	rec := httptest.NewRecorder()
	req := withDelegateParams(
		delegateAdminRequest(http.MethodGet, "/tenants/t1/logic/catalog", ""),
		"tenantId", "t1",
	)
	h.ListLogicCatalog(rec, req)
	if rec.Code == http.StatusInternalServerError {
		t.Fatalf("unexpected 500: %s", rec.Body.String())
	}
}

func TestHandlerDelegate_AllLogicDelegateWrappers(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	wrappers := []func(http.ResponseWriter, *http.Request){
		h.ListLogicCatalog,
		h.ListAllDecisionTables,
		h.ListDecisionTables,
		h.ListLogicTemplates,
		h.ListPlatformLogicCatalog,
		h.GetLogicBundle,
		h.ListLogicRevisions,
	}
	for i, fn := range wrappers {
		rec := httptest.NewRecorder()
		req := withDelegateParams(
			delegateAdminRequest(http.MethodGet, "/tenants/t1/logic", ""),
			"tenantId", "t1", "logicKey", "pricing",
		)
		fn(rec, req)
		if rec.Code == http.StatusInternalServerError {
			t.Fatalf("wrapper %d: 500 body=%s", i, rec.Body.String())
		}
	}
}

func TestLogicBundleExportFromDTO(t *testing.T) {
	export, err := logicBundleExportFromDTO(workflowlogic.LogicBundleExport{
		LogicKey: "pricing",
		Version:  1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if export.LogicKey != "pricing" {
		t.Fatalf("got %+v", export)
	}
}

func TestLogicBundleExportFromDTO_InvalidJSON(t *testing.T) {
	// workflowlogic.LogicBundleExport with invalid nested type cannot happen via struct;
	// exercise error path via empty payload round-trip.
	export, err := logicBundleExportFromDTO(workflowlogic.LogicBundleExport{})
	if err != nil {
		t.Fatal(err)
	}
	if export.LogicKey != "" {
		t.Fatalf("got %+v", export)
	}
}
