package workflow

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
)

// A run of the approval routing rule started from the API had no approval
// request: it waited for a decision nothing could bring, and the runs page
// refuses to signal or cancel such runs, so it waited forever.
func TestStartLogicProcessRefusesTheApprovalRoutingRule(t *testing.T) {
	adapter := &logicServiceAdapter{svc: newDelegateTestHandler(t, &delegateWorkflowPool{}).svc()}
	_, err := adapter.StartLogicProcess(extendedDelegateCtx(), route.ApprovalRouteLogicKey, workflowlogic.StartLogicProcessRequest{
		Input: map[string]any{"entity_type": "purchase_order", "amount": 5000.0},
	})
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403, got %v", err)
	}
}

// Tables that are not a list of tables used to fail the import with a 500.
func TestImportLogicBundleWithMalformedTablesIsABadRequest(t *testing.T) {
	for _, tables := range []string{`{}`, `[{"id": 5}]`, `"x"`} {
		_, err := logicBundleExportFromDTO(workflowlogic.LogicBundleExport{LogicKey: "pricing", Tables: json.RawMessage(tables)})
		var appErr *apperr.AppError
		if !errors.As(err, &appErr) || appErr.Status != http.StatusBadRequest {
			t.Fatalf("tables %s: want 400, got %v", tables, err)
		}
	}
}
