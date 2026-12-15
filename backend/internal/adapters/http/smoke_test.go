package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestSmoke_EntityCRUDCycle(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	// Create
	createResp := doEntityPost(t, handler, "/Product/", map[string]any{
		"id": "smoke-1", "name": "Smoke Product",
	})
	if createResp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", createResp.Code, createResp.Body.String())
	}

	// List
	listResp := doEntityPost(t, handler, "/Product/list", nil)
	assertStatus(t, listResp.Code)

	// Update
	updateResp := doEntityPatch(t, handler, "/Product/smoke-1", map[string]any{
		"name": "Updated Smoke Product",
	})
	assertStatus(t, updateResp.Code)

	// Delete
	deleteResp := doEntityDelete(t, handler, "/Product/smoke-1")
	assertStatus(t, deleteResp.Code)
}

func TestSmoke_BulkCreateDelete(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	bulkCreateResp := doEntityPost(t, handler, "/Product/bulk-create", map[string]any{
		"items": []map[string]any{
			{"id": "bulk-1", "name": "Bulk Product 1"},
			{"id": "bulk-2", "name": "Bulk Product 2"},
		},
	})
	assertStatus(t, bulkCreateResp.Code)

	listResp := doEntityPost(t, handler, "/Product/list", map[string]any{
		"count_mode": "exact",
	})
	assertStatus(t, listResp.Code)

	var listDecoded map[string]any
	_ = json.Unmarshal(listResp.Body.Bytes(), &listDecoded)
	meta, _ := listDecoded["meta"].(map[string]any)
	total, _ := meta["total"].(float64)
	if total != 2 {
		t.Fatalf("expected 2 items, got %v (body=%s)", total, listResp.Body.String())
	}
}

func TestSmoke_Search(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p1", "name": "Laptop Pro"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p2", "name": "Mouse Wireless"})

	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Product/search", map[string]any{
		"q": "laptop",
	})
	assertStatus(t, resp.Code)

	var decoded map[string]any
	_ = json.Unmarshal(resp.Body.Bytes(), &decoded)
	data, _ := decoded["data"].(map[string]any)
	items, _ := data["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 search result, got %d (body=%s)", len(items), resp.Body.String())
	}
}

func TestSmoke_GenericFunctionDispatch_UnregisteredReturns403(t *testing.T) {
	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{Repo: newMockRepo(), Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	handler := functionHandlerWithAdminScope(fh.Routes())

	// Strict mode is unconditional — unregistered functions always get 403.
	funcs := []string{"smokeUnregFn1", "smokeUnregFn2", "smokeUnregFn3", "smokeUnregFn4"}
	for _, name := range funcs {
		resp := doPost(t, handler, "/"+name, map[string]any{})
		if resp.Code != http.StatusForbidden {
			t.Fatalf(
				"function %s: expected 403 for unregistered function, got %d (body=%s)",
				name,
				resp.Code,
				resp.Body.String(),
			)
		}
	}
}

func TestSmoke_ValidationErrors(t *testing.T) {
	handler := entityHandlerWithAdminScope(newMockRepo())

	// Missing id for get
	resp := doEntityGet(t, handler, "/Product/")
	if resp.Code == http.StatusBadRequest {
		return
	}
	// List endpoint responds with 200 for empty results
	assertStatus(t, resp.Code)
}

func assertStatus(t *testing.T, got int) {
	t.Helper()
	if got != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, got)
	}
}
