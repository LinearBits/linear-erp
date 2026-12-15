package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestBookmarkNamesADocumentAndAList(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Document", map[string]any{"id": "doc-1", "title": "Tea"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	bookmarks := NewKbBookmarkService(deps)
	ctx := context.Background()

	if _, err := bookmarks.Create(ctx, map[string]any{"document_id": "missing"}); err == nil {
		t.Fatal("a bookmark must not point at a missing document")
	}
	if _, err := bookmarks.Create(ctx, map[string]any{"list_id": "favorites"}); err == nil {
		t.Fatal("a bookmark without a document must be refused")
	}
	created, err := bookmarks.Create(ctx, map[string]any{"document_id": "doc-1"})
	if err != nil {
		t.Fatalf("create bookmark: %v", err)
	}
	if created["document_id"] != "doc-1" || created["list_id"] != "favorites" {
		t.Fatalf("bookmark = %#v", created)
	}
	if _, err := bookmarks.Create(ctx, map[string]any{
		"document_id": "doc-1", "list_id": strings.Repeat("a", 129),
	}); err == nil {
		t.Fatal("a list name over 128 characters must be refused")
	}
	if _, err := bookmarks.Update(ctx, convID(created["id"]), map[string]any{"document_id": "gone"}); err == nil {
		t.Fatal("a bookmark must not be moved onto a missing document")
	}
}
