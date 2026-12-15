package http

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// countOnRequestRepo counts a list only when its filters ask for it, like the
// Postgres repository (the plain mock always counts, which hid the bug).
type countOnRequestRepo struct{ *mockRepo }

func (r countOnRequestRepo) List(
	ctx context.Context, entity string, filters map[string]any, limit, offset int32,
) ([]map[string]any, int64, error) {
	items, total, err := r.mockRepo.List(ctx, entity, filters, limit, offset)
	if include, _ := filters["include_total"].(bool); !include {
		total = 0
	}
	return items, total, err
}

// A plain list with count_mode=exact must carry its total: the frontend's
// "fetch all pages" reads total 0 as a complete list and stops after page one.
func TestEntityList_ExactCountOnThePlainPathReturnsTheTotal(t *testing.T) {
	repo := newMockRepo()
	repo.data["Product"] = map[string]map[string]any{}
	for _, id := range []string{"p-1", "p-2", "p-3"} {
		repo.data["Product"][id] = map[string]any{"id": id, "name": id}
	}
	handler := entityHandlerWithAdminScope(countOnRequestRepo{repo})

	resp := doEntityPost(t, handler, "/Product/list", map[string]any{
		"page": 1, "size": 2, "count_mode": "exact", "response_mode": "paginated",
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	data, _ := decoded["data"].(map[string]any)
	if total, _ := data["total"].(float64); int(total) != 3 {
		t.Fatalf("total = %v, want 3: %s", data["total"], resp.Body.String())
	}
}
