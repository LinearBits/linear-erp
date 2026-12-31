package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestDocumentSaveKeepsContentAndReviewPublishesIt(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("User", map[string]any{"id": "author", "tenant_id": "t1", "full_name": "Ann Author"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	docs := NewDocumentService(deps)
	author := tenant.WithScope(context.Background(), tenant.Scope{UserID: "author", TenantID: "t1", CompanyID: "c1"})
	reviewer := tenant.WithScope(context.Background(), tenant.Scope{UserID: "reviewer", TenantID: "t1", CompanyID: "c1"})

	if _, err := docs.Create(author, map[string]any{"title": "Tea", "status": "published"}); err == nil {
		t.Fatal("a document must not be created published")
	}
	created, err := docs.Create(author, map[string]any{
		"title": "  Tea  ", "content": "steep", "is_public": true, "author_id": "author",
	})
	if err != nil {
		t.Fatalf("create document: %v", err)
	}
	if created["title"] != "Tea" || created["status"] != "draft" || created["approval_status"] != "draft" || created["is_public"] != true ||
		created["author_id"] != "author" || created["author_name"] != "Ann Author" {
		t.Fatalf("document = %#v", created)
	}
	id := convID(created["id"])
	if _, err := docs.Update(author, id, map[string]any{"content": "steep longer", "is_public": false}); err != nil {
		t.Fatalf("save content: %v", err)
	}
	if _, err := docs.Update(author, id, map[string]any{"status": "published"}); err == nil {
		t.Fatal("a content save must not publish the document")
	}
	if _, err := docs.Update(author, id, map[string]any{"approval_status": "pending_review"}); err != nil {
		t.Fatalf("submit for review: %v", err)
	}
	if _, err := docs.Update(author, id, map[string]any{"approval_status": "approved", "status": "published"}); err == nil {
		t.Fatal("the author must not approve their own document")
	}
	published, err := docs.Update(reviewer, id, map[string]any{"approval_status": "approved"})
	if err != nil {
		t.Fatalf("approve document: %v", err)
	}
	if published["approval_status"] != "approved" || published["status"] != "published" {
		t.Fatalf("published = %#v", published)
	}
}

// A client that reads a document and saves it back sends the stored record,
// empty lock columns included. Only a save that sets a lock is refused.
func TestDocumentUpdateAcceptsTheStoredRecord(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Document", map[string]any{
		"id": "d1", "tenant_id": "t1", "company_id": "c1", "title": "Tea", "content": "steep",
		"status": "draft", "approval_status": "draft", "is_public": false, "author_id": "author",
		"locked_by": nil, "locked_at": nil, "lock_expires_at": nil,
		"view_count": 3, "helpful_count": 0, "not_helpful_count": 0,
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	docs := NewDocumentService(deps)
	author := tenant.WithScope(context.Background(), tenant.Scope{UserID: "author", TenantID: "t1", CompanyID: "c1"})

	record := map[string]any{
		"id": "d1", "title": "Green tea", "content": "steep", "status": "draft", "approval_status": "draft",
		"is_public": false, "author_id": "author", "locked_by": nil, "locked_at": nil, "lock_expires_at": nil,
		"view_count": 3, "helpful_count": 0, "not_helpful_count": 0,
	}
	updated, err := docs.Update(author, "d1", record)
	if err != nil {
		t.Fatalf("saving the stored record with a new title: %v", err)
	}
	if updated["title"] != "Green tea" || updated["locked_by"] != nil {
		t.Fatalf("updated = %#v", updated)
	}
	if _, err := docs.Update(author, "d1", map[string]any{"locked_by": "author"}); err == nil {
		t.Fatal("a save must not take the edit lock")
	}
	if _, err := docs.Create(author, map[string]any{"title": "Coffee", "lock_expires_at": "2026-10-06T10:00:00Z"}); err == nil {
		t.Fatal("a new document must not carry a lock")
	}
}

func TestDocumentNonAuthorEditResetsApproval(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Document", map[string]any{
		"id": "d2", "tenant_id": "t1", "company_id": "c1", "title": "Approved Policy", "content": "original",
		"status": "published", "approval_status": "approved", "author_id": "author", "created_by_id": "author",
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	docs := NewDocumentService(deps)
	editor := tenant.WithScope(context.Background(), tenant.Scope{UserID: "other-editor", TenantID: "t1", CompanyID: "c1"})

	updated, err := docs.Update(editor, "d2", map[string]any{"content": "tampered"})
	if err != nil {
		t.Fatalf("update document: %v", err)
	}
	if updated["approval_status"] != "pending_review" {
		t.Fatalf("approval_status = %v, want pending_review after non-author edit", updated["approval_status"])
	}
}
