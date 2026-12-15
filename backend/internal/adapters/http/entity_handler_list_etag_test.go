package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
)

// orderedRepo lists rows in id order, as the Postgres repository does (the
// plain mock follows map order).
type orderedRepo struct{ *mockRepo }

func (r orderedRepo) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	items, _, err := r.mockRepo.List(ctx, entity, filters, 10_000, 0)
	sort.Slice(items, func(i, j int) bool { return items[i]["id"].(string) < items[j]["id"].(string) })
	end := min(int(offset)+int(limit), len(items))
	return items[min(int(offset), len(items)):end], err
}

func getEntityList(t *testing.T, h http.Handler, ifNoneMatch string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/Product?count_mode=pending&size=50", nil)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The web client lists with GET and the browser revalidates what it kept. The
// list's validator was the newest updated_at, which a deleted row does not
// move, and the page could be reused for 30 seconds without asking: a deleted
// record stayed on screen, and a company switch showed the other company's rows.
func TestEntityList_PendingListIsRevalidatedAgainstItsRows(t *testing.T) {
	repo := newMockRepo()
	repo.data["Product"] = map[string]map[string]any{
		"p-1": {"id": "p-1", "name": "one", "updated_at": "2026-10-01T10:00:00Z"},
		"p-2": {"id": "p-2", "name": "two", "updated_at": "2026-10-02T10:00:00Z"},
	}
	handler := entityHandlerWithAdminScope(orderedRepo{repo})

	first := getEntityList(t, handler, "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("status=%d etag=%q body=%s", first.Code, etag, first.Body.String())
	}
	if cc := first.Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Fatalf("Cache-Control = %q: the browser must ask before reusing a list (company and tenant are not in the URL)", cc)
	}
	if same := getEntityList(t, handler, etag); same.Code != http.StatusNotModified {
		t.Fatalf("unchanged list: status=%d, want 304", same.Code)
	}

	// Delete the row that is not the newest: the newest updated_at stays.
	delete(repo.data["Product"], "p-1")
	after := getEntityList(t, handler, etag)
	if after.Code != http.StatusOK || strings.Contains(after.Body.String(), "p-1") || after.Header().Get("ETag") == etag {
		t.Fatalf("after a delete: status=%d etag=%q body=%s, want the new list", after.Code, after.Header().Get("ETag"), after.Body.String())
	}
}
