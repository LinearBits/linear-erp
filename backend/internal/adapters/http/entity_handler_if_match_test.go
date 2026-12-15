package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func patchWithIfMatch(h http.Handler, path, ifMatch string, body map[string]any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPatch, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Two people edit the same record: the second save carries the ETag of the
// copy it edited and is refused with 412 instead of silently overwriting.
func TestEntityHandler_UpdateIfMatch(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "im-1", "name": "Old", "tenant_id": "test-tenant", "company_id": "test-company"})
	handler := entityHandlerWithAdminScope(repo)

	get := doEntityGet(t, handler, "/Product/im-1")
	etag := get.Header().Get("ETag")
	if get.Code != http.StatusOK || etag == "" {
		t.Fatalf("get: %d etag=%q", get.Code, etag)
	}
	first := patchWithIfMatch(handler, "/Product/im-1", etag, map[string]any{"name": "First"})
	if first.Code != http.StatusOK {
		t.Fatalf("first save with a current ETag: %d %s", first.Code, first.Body.String())
	}
	if first.Header().Get("ETag") == "" || first.Header().Get("ETag") == etag {
		t.Fatalf("a save must answer the new ETag, got %q", first.Header().Get("ETag"))
	}
	second := patchWithIfMatch(handler, "/Product/im-1", etag, map[string]any{"name": "Second"})
	if second.Code != http.StatusPreconditionFailed {
		t.Fatalf("a save based on a stale copy: %d, want 412 (%s)", second.Code, second.Body.String())
	}
	if plain := patchWithIfMatch(handler, "/Product/im-1", "", map[string]any{"name": "NoHeader"}); plain.Code != http.StatusOK {
		t.Fatalf("a save without If-Match keeps working: %d", plain.Code)
	}
}

// The web app cannot read ETag cross-origin: it sends the updated_at of the row it
// edited in the body, and a save based on a stale row is refused the same way.
func TestEntityHandler_UpdateIfUpdatedAt(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{
		"id": "iu-1", "name": "Old", "tenant_id": "test-tenant", "company_id": "test-company",
		"updated_at": "2026-10-12T10:00:00.123456Z",
	})
	handler := entityHandlerWithAdminScope(repo)

	stale := patchWithIfMatch(handler, "/Product/iu-1", "", map[string]any{
		"name": "Stale", "__if_updated_at": "2026-10-12T09:00:00Z",
	})
	if stale.Code != http.StatusPreconditionFailed {
		t.Fatalf("a save based on an older updated_at: %d, want 412 (%s)", stale.Code, stale.Body.String())
	}
	// The same instant written with another offset is the same version.
	current := patchWithIfMatch(handler, "/Product/iu-1", "", map[string]any{
		"name": "Current", "__if_updated_at": "2026-10-12T12:00:00.123456+02:00",
	})
	if current.Code != http.StatusOK {
		t.Fatalf("a save based on the current row: %d %s", current.Code, current.Body.String())
	}
	if strings.Contains(current.Body.String(), "__if_updated_at") {
		t.Fatalf("the precondition must not be stored or echoed: %s", current.Body.String())
	}
}

func TestUpdatedAtUnchanged(t *testing.T) {
	at := time.Date(2026, 10, 12, 10, 0, 0, 123456000, time.UTC)
	cases := []struct {
		name     string
		stored   any
		expected string
		want     bool
	}{
		{"same instant", at, "2026-10-12T10:00:00.123456Z", true},
		{"newer row", at.Add(time.Second), "2026-10-12T10:00:00.123456Z", false},
		{"no stored version", nil, "2026-10-12T10:00:00Z", true},
		{"unreadable expectation", at, "yesterday", true},
		{"string row", "2026-10-12 10:00:00.123456+00:00", "2026-10-12T10:00:00.123456Z", true},
	}
	for _, c := range cases {
		if got := updatedAtUnchanged(c.stored, c.expected); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestExpectedUpdatedAtMustBeATimestamp(t *testing.T) {
	for _, bad := range []any{123, true, []any{"x"}, map[string]any{"a": 1}, "yesterday"} {
		patch := map[string]any{"name": "x", "__if_updated_at": bad}
		if _, _, err := takeExpectedUpdatedAt(patch); err == nil {
			t.Errorf("%v was accepted as a version; the save would run unchecked", bad)
		}
		if _, left := patch["__if_updated_at"]; left {
			t.Errorf("%v: the reserved field stayed in the patch", bad)
		}
	}
	for _, none := range []any{nil, "", "  "} {
		patch := map[string]any{"name": "x", "__if_updated_at": none}
		if _, has, err := takeExpectedUpdatedAt(patch); err != nil || has {
			t.Errorf("%v means no version held: has=%v err=%v", none, has, err)
		}
	}
	if text, has, err := takeExpectedUpdatedAt(map[string]any{"__if_updated_at": " 2026-10-12T10:00:00Z "}); err != nil || !has || text != "2026-10-12T10:00:00Z" {
		t.Errorf("a timestamp is a version: %q %v %v", text, has, err)
	}
}

// A precondition is only worth what the lock under it is: the row is locked
// before it is compared, also for entities whose writes need no lock otherwise.
func TestEntityHandler_PreconditionLocksTheRow(t *testing.T) {
	repo := &lockSpyRepo{mockRepo: newMockRepo()}
	_, _ = repo.Create(t.Context(), "Product", map[string]any{
		"id": "lk-1", "name": "Old", "tenant_id": "test-tenant", "company_id": "test-company",
		"updated_at": "2026-10-12T10:00:00Z",
	})
	handler := entityHandlerWithAdminScope(repo)

	if rec := patchWithIfMatch(handler, "/Product/lk-1", "", map[string]any{"name": "Plain"}); rec.Code != http.StatusOK {
		t.Fatalf("plain save: %d %s", rec.Code, rec.Body.String())
	}
	if len(repo.locked) != 0 {
		t.Fatalf("a save without a precondition took a lock: %v", repo.locked)
	}
	rec := patchWithIfMatch(handler, "/Product/lk-1", "", map[string]any{"name": "Checked", "__if_updated_at": "2026-10-12T10:00:00Z"})
	if rec.Code != http.StatusOK && rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("save with a precondition: %d %s", rec.Code, rec.Body.String())
	}
	if len(repo.locked) != 1 || repo.locked[0] != "Product" {
		t.Fatalf("the row was compared without a lock: %v", repo.locked)
	}
}
