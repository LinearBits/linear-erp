package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEntityHandler_cursorPageResponse(t *testing.T) {
	h := NewEntityHandler(crud.NewCRUDPort(testutil.NewMockEntityRepository()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	rr := httptest.NewRecorder()
	items := []map[string]any{{"id": "cursor-id", "name": "a"}}
	h.cursorPageResponse(rr, items, 100, 50, false, "")
	if rr.Code != 200 {
		t.Fatalf("status %d", rr.Code)
	}
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Data["next_cursor"] != "cursor-id" {
		t.Fatalf("next_cursor: %v", envelope.Data)
	}
}

func TestEntityHandler_cursorPageResponse_EmptyItems(t *testing.T) {
	h := NewEntityHandler(crud.NewCRUDPort(testutil.NewMockEntityRepository()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	rr := httptest.NewRecorder()
	h.cursorPageResponse(rr, nil, 0, 0, false, "")
	if rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &envelope)
	if envelope.Data["next_cursor"] != nil {
		t.Fatal("expected no next_cursor for empty items")
	}
}

// A cursor page orders by id only; asking it to sort or search must be refused
// rather than answered with a wider, differently ordered list.
func TestEntityHandler_CursorWithSortIsRefused(t *testing.T) {
	handler := entityHandlerWithAdminScope(newMockRepo())
	if resp := doEntityGet(t, handler, "/Product?cursor=abc&sort=-name"); resp.Code != http.StatusBadRequest {
		t.Fatalf("cursor+sort: expected 400, got %d %s", resp.Code, resp.Body.String())
	}
	if resp := doEntityGet(t, handler, "/Product?cursor=abc"); resp.Code != http.StatusOK {
		t.Fatalf("plain cursor page: expected 200, got %d %s", resp.Code, resp.Body.String())
	}
}
