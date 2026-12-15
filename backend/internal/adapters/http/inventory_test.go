package http

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestInventory_StockTransferCreate(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/StockTransfer/", map[string]any{
		"id":                "st-1",
		"name":              "Warehouse Transfer",
		"from_warehouse_id": "warehouse-1",
		"to_warehouse_id":   "warehouse-2",
	})
	if resp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", resp.Code, resp.Body.String())
	}
}

func TestInventory_StockCountCreate(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/StockCount/", map[string]any{
		"id":           "sc-1",
		"name":         "Cycle Count",
		"warehouse_id": "warehouse-1",
	})
	if resp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", resp.Code, resp.Body.String())
	}
}

func TestInventory_StockReservationLifecycle(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	createResp := doEntityPost(t, handler, "/StockReservation/", map[string]any{
		"id":           "sr-1",
		"name":         "Order Reserve",
		"product_id":   "product-1",
		"warehouse_id": "warehouse-1",
	})
	if createResp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", createResp.Code, createResp.Body.String())
	}

	getResp := doEntityGet(t, handler, "/StockReservation/sr-1")
	if getResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for get, got %d body=%s", getResp.Code, getResp.Body.String())
	}

	updateResp := doEntityPatch(t, handler, "/StockReservation/sr-1", map[string]any{
		"name": "Updated Reserve",
	})
	if updateResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for update, got %d body=%s", updateResp.Code, updateResp.Body.String())
	}

	// An active hold is only ended by its workflow action (releaseStockReservation);
	// a generic delete is refused and the record stays.
	deleteResp := doEntityDelete(t, handler, "/StockReservation/sr-1")
	if deleteResp.Code != http.StatusConflict {
		t.Fatalf("expected 409 for delete of an active reservation, got %d body=%s", deleteResp.Code, deleteResp.Body.String())
	}
	if stillThere := doEntityGet(t, handler, "/StockReservation/sr-1"); stillThere.Code != http.StatusOK {
		t.Fatalf("expected refused delete to keep the reservation, got %d body=%s", stillThere.Code, stillThere.Body.String())
	}
}

func TestInventory_BatchTracking(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	createResp := doEntityPost(t, handler, "/Batch/", map[string]any{
		"id":         "batch-1",
		"name":       "Batch Lot 001",
		"product_id": "product-1",
	})
	if createResp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", createResp.Code, createResp.Body.String())
	}

	listResp := doEntityPost(t, handler, "/Batch/list", map[string]any{"count_mode": "exact"})
	if listResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for list, got %d body=%s", listResp.Code, listResp.Body.String())
	}

	var listDecoded map[string]any
	if err := json.Unmarshal(listResp.Body.Bytes(), &listDecoded); err != nil {
		t.Fatalf("failed to decode list envelope: %v", err)
	}
	meta, _ := listDecoded["meta"].(map[string]any)
	total, _ := meta["total"].(float64)
	if total < 1 {
		t.Fatalf("expected total >= 1, got %v", total)
	}
}
