package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEntityHandlerGenericRevisionRoutesUseCRUDService(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(context.Background(), "Product", map[string]any{"id": "product-1", "name": "Revision Probe"})
	handler := entityHandlerWithAdminScope(repo)

	listReq := httptest.NewRequest(http.MethodGet, "/Product/product-1/revisions", nil)
	listResp := httptest.NewRecorder()
	handler.ServeHTTP(listResp, listReq)
	if listResp.Code != http.StatusOK {
		t.Fatalf("list revisions: got %d body=%s", listResp.Code, listResp.Body.String())
	}

	rollbackReq := httptest.NewRequest(http.MethodPost, "/Product/product-1/rollback/missing-revision", nil)
	rollbackResp := httptest.NewRecorder()
	handler.ServeHTTP(rollbackResp, rollbackReq)
	if rollbackResp.Code != http.StatusNotFound {
		t.Fatalf("rollback missing revision: got %d body=%s", rollbackResp.Code, rollbackResp.Body.String())
	}
}

func TestEntityHandlerRejectsGenericWritesForReadOnlyEntity(t *testing.T) {
	const entity = "ReadOnlyContractProbe"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: "read_only_contract_probes", ReadOnly: true})
	h := NewEntityHandler(crud.NewCRUDPort(newMockRepo()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})

	nextCalled := false
	handler := h.requireGenericEntityWrite(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		nextCalled = true
	}))
	req := httptest.NewRequest(http.MethodPost, "/entities/"+entity, nil)
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add("entityName", entity)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeCtx))
	resp := httptest.NewRecorder()

	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d body=%s", resp.Code, resp.Body.String())
	}
	if nextCalled {
		t.Fatal("read-only mutation reached next handler")
	}
}

func TestEntityHandlerRollbackObeysLifecycleStatusRules(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(context.Background(), "PurchaseOrder", map[string]any{"id": "po-1", "status": "draft"})
	_, _ = repo.Create(context.Background(), "entity_revisions", map[string]any{
		"id": "rev-1", "entity_name": "PurchaseOrder", "entity_id": "po-1",
		"previous_data": map[string]any{"id": "po-1", "status": "approved"},
	})
	handler := entityHandlerWithAdminScope(repo)

	req := httptest.NewRequest(http.MethodPost, "/PurchaseOrder/po-1/rollback/rev-1", nil)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusForbidden {
		t.Fatalf("rollback into a workflow-only status: got %d body=%s", resp.Code, resp.Body.String())
	}
	row, _ := repo.Get(context.Background(), "PurchaseOrder", "po-1")
	if row["status"] != "draft" {
		t.Fatalf("rollback changed the row: %v", row)
	}
}

func TestEntityHandlerRollbackRestoresOrdinarySnapshot(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(context.Background(), "PurchaseOrder", map[string]any{"id": "po-2", "status": "draft", "notes": "new"})
	_, _ = repo.Create(context.Background(), "entity_revisions", map[string]any{
		"id": "rev-2", "entity_name": "PurchaseOrder", "entity_id": "po-2",
		"previous_data": map[string]any{"id": "po-2", "status": "draft", "notes": "old"},
	})
	handler := entityHandlerWithAdminScope(repo)

	req := httptest.NewRequest(http.MethodPost, "/PurchaseOrder/po-2/rollback/rev-2", nil)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("ordinary rollback: got %d body=%s", resp.Code, resp.Body.String())
	}
}
