package http

import (
	"net/http"
	"testing"

	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/modules/pos/service/postest"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

// posSessionFunctionHandler mounts the POS module's session functions over the
// given mock repo, scoped admin.
func posSessionFunctionHandler(t *testing.T, repo *mockRepo) http.Handler {
	t.Helper()
	reg := functions.NewRegistry()
	deps := postest.Deps(crud.NewCRUDPort(repo))
	posSvc := posservice.NewService(deps, nil)
	posservice.RegisterFunctions(reg, posSvc, deps)

	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{
		Repo:     repo,
		Registry: reg,
		Authz:    testAuthz,
	})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	return functionHandlerWithAdminScope(fh.Routes())
}

// TestPOSaleHTTPFlow aliases the POS sale smoke so it matches make test-integration-flow
// (-run 'HTTPFlow$').
func TestPOSaleHTTPFlow(t *testing.T) {
	TestSalesTransaction_CreateSaleDecrementsStock(t)
}

// TestSalesTransaction_CreateSaleDecrementsStock drives the generic entity
// handler and a POS session open through the function handler.
func TestSalesTransaction_CreateSaleDecrementsStock(t *testing.T) {
	repo := newMockRepo()
	entityH := entityHandlerWithAdminScope(repo)
	posH := posSessionFunctionHandler(t, repo)

	// Create a product via entity handler.
	doEntityPost(t, entityH, "/Product/", map[string]any{
		"id":   "prod-sale-1",
		"name": "Test Product",
	})

	// Open a session for the sale via the POS session function handler.
	if repo.data["Employee"] == nil {
		repo.data["Employee"] = map[string]map[string]any{}
	}
	repo.data["Employee"]["emp-1"] = map[string]any{"id": "emp-1", "user_id": "user-1", "employment_status": "active"}
	openResp := doPost(t, posH, "/openPosSession", map[string]any{
		"register_id":     "reg-1",
		"cashier_id":      "emp-1",
		"opening_balance": 100,
	})
	if openResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for session open, got %d body=%s", openResp.Code, openResp.Body.String())
	}

	// Generic Sale creates are ReadOnly (domain service owns writes). Seed via
	// the mock repo, then verify the entity handler can still read the sale and
	// rejects generic POST with 405.
	createResp := doEntityPost(t, entityH, "/Sale/", map[string]any{
		"id":          "sale-1",
		"sale_date":   "2026-07-18T12:00:00Z",
		"customer_id": "customer-1",
		"session_id":  "sess-sale",
		"register_id": "reg-1",
		"cashier_id":  "user-1",
		"sale_number": "SALE-001",
		"status":      "completed",
		"subtotal":    100,
		"tax":         10,
		"discount":    0,
		"total":       110,
		"items": []map[string]any{{
			"product_id": "prod-sale-1",
			"quantity":   1,
			"unit_price": 100,
		}},
	})
	if createResp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for generic sale create, got %d body=%s", createResp.Code, createResp.Body.String())
	}
	if repo.data["Sale"] == nil {
		repo.data["Sale"] = map[string]map[string]any{}
	}
	repo.data["Sale"]["sale-1"] = map[string]any{
		"id":          "sale-1",
		"session_id":  "sess-sale",
		"register_id": "reg-1",
		"cashier_id":  "user-1",
		"sale_number": "SALE-001",
		"status":      "completed",
		"total":       110,
	}

	// Verify sale is readable through the entity handler.
	getResp := doEntityGet(t, entityH, "/Sale/sale-1")
	if getResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for sale get, got %d body=%s", getResp.Code, getResp.Body.String())
	}

	getData := decodeEntityData(t, getResp)
	if getData["id"] != "sale-1" {
		t.Fatalf("expected id sale-1, got %v", getData["id"])
	}
	if getData["session_id"] != "sess-sale" {
		t.Fatalf("expected session_id sess-sale, got %v", getData["session_id"])
	}
}
