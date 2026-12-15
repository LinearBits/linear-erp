package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func doEntityPut(t *testing.T, h http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Lifecycle statuses move only through their functions; the generic API
// accepts an echoed status and free statuses only.
func TestEntityHandler_GenericWritesCannotDriveLifecycleStatus(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(context.Background(), "Timesheet", map[string]any{"id": "ts-1", "status": "submitted", "notes": "week 1"})
	handler := entityHandlerWithAdminScope(repo)

	if rec := doEntityPut(t, handler, "/Timesheet/ts-1", map[string]any{"status": "approved"}); rec.Code != http.StatusForbidden {
		t.Fatalf("approve via update: got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doEntityPut(t, handler, "/Timesheet/ts-1", map[string]any{"status": "submitted", "notes": "week 2"}); rec.Code != http.StatusOK {
		t.Fatalf("echoed status edit: got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doEntityPost(t, handler, "/Promotion/", map[string]any{"id": "p-1", "name": "Launch", "promotion_type": "percentage", "status": "active"}); rec.Code != http.StatusForbidden {
		t.Fatalf("create promotion already active: got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doEntityPost(t, handler, "/Promotion/bulk-create", map[string]any{"items": []map[string]any{{"name": "B", "promotion_type": "percentage", "status": "paused"}}}); rec.Code != http.StatusForbidden {
		t.Fatalf("bulk create promotion paused: got %d body=%s", rec.Code, rec.Body.String())
	}
}

// A record a workflow action has moved (approved, posted, ...) cannot be
// removed through the generic API, singly or in bulk.
func TestEntityHandler_GenericDeleteRespectsLifecycleStatus(t *testing.T) {
	repo := newMockRepo()
	ctx := context.Background()
	_, _ = repo.Create(ctx, "Timesheet", map[string]any{"id": "ts-approved", "status": "approved"})
	_, _ = repo.Create(ctx, "Timesheet", map[string]any{"id": "ts-draft", "status": "draft"})
	handler := entityHandlerWithAdminScope(repo)

	if rec := doEntityDelete(t, handler, "/Timesheet/ts-approved"); rec.Code != http.StatusConflict {
		t.Fatalf("delete approved timesheet: got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doEntityPost(t, handler, "/Timesheet/bulk-delete", map[string]any{"ids": []string{"ts-approved"}}); rec.Code != http.StatusConflict {
		t.Fatalf("bulk delete with an approved timesheet: got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doEntityDelete(t, handler, "/Timesheet/ts-draft"); rec.Code != http.StatusOK {
		t.Fatalf("delete draft timesheet: got %d body=%s", rec.Code, rec.Body.String())
	}
}

// Every bulk item is checked against the stored row, so one record cannot be
// patched twice in a batch (the second check would see a stale row).
func TestEntityHandler_BulkUpdateRejectsRepeatedID(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(context.Background(), "Timesheet", map[string]any{"id": "ts-1", "status": "draft"})
	handler := entityHandlerWithAdminScope(repo)

	rec := doEntityPost(t, handler, "/Timesheet/bulk-update", map[string]any{"items": []map[string]any{
		{"id": "ts-1", "notes": "a"},
		{"id": "ts-1", "notes": "b"},
	}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("repeated id: got %d body=%s", rec.Code, rec.Body.String())
	}
}

type lockSpyRepo struct {
	*mockRepo
	locked []string
}

func (r *lockSpyRepo) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	r.locked = append(r.locked, entity)
	return r.mockRepo.ListForUpdate(ctx, entity, filters, limit, offset)
}

// The status/money checks of a generic write read the row under the same
// lock lifecycle actions take, so a concurrent approve cannot land between
// the check and the write; entities without such rules are not locked.
func TestEntityHandler_GenericWritesLockStateDependentRows(t *testing.T) {
	repo := &lockSpyRepo{mockRepo: newMockRepo()}
	ctx := context.Background()
	_, _ = repo.Create(ctx, "Timesheet", map[string]any{"id": "ts-1", "status": "draft"})
	_, _ = repo.Create(ctx, "Product", map[string]any{"id": "p-1", "name": "Tea"})
	handler := entityHandlerWithAdminScope(repo)

	if rec := doEntityPut(t, handler, "/Timesheet/ts-1", map[string]any{"notes": "x"}); rec.Code != http.StatusOK {
		t.Fatalf("timesheet edit: got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doEntityPut(t, handler, "/Product/p-1", map[string]any{"name": "Green tea"}); rec.Code != http.StatusOK {
		t.Fatalf("product edit: got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.locked) != 1 || repo.locked[0] != "Timesheet" {
		t.Fatalf("locked = %v, want only the lifecycle entity", repo.locked)
	}
}
