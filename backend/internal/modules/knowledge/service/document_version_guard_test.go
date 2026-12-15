package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// versionDeps is a store holding documents doc-1 and doc-2 of company c1, with
// real role permissions, and a manager's context in that company.
func versionDeps(t *testing.T) (pluginkit.ServiceDeps, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Document",
		map[string]any{"id": "doc-1", "tenant_id": "t1", "company_id": "c1", "title": "Opening hours"},
		map[string]any{"id": "doc-2", "tenant_id": "t1", "company_id": "c1", "title": "Closing"},
	)
	repo.Seed("User", map[string]any{"id": "u-manager", "tenant_id": "t1", "full_name": "Amira Haddad"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	pluginkit.RegisterCapability(deps.Registry, pluginkit.AuthorizationCapability, authztest.RealAuthorizationPort())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u-manager", TenantID: "t1", CompanyID: "c1", Role: "manager"})
	return deps, repo, ctx
}

func TestDocumentVersionAppendsAndRefusesRewrites(t *testing.T) {
	deps, repo, ctx := versionDeps(t)
	versions := NewDocumentVersionService(deps)

	created, err := versions.Create(ctx, map[string]any{
		"document_id":    "doc-1",
		"version_number": "1",
		"title":          "Opening hours",
		"content":        []any{map[string]any{"type": "paragraph", "content": "Nine to five"}},
		"change_summary": "Auto-archived before update",
	})
	if err != nil {
		t.Fatalf("archive version: %v", err)
	}
	id, _ := created["id"].(string)
	if _, err := versions.Update(ctx, id, map[string]any{"content": "rewritten"}); err == nil {
		t.Fatal("a rewrite must be refused")
	}
	if err := versions.Delete(ctx, id); err == nil {
		t.Fatal("a delete must be refused")
	}
	if _, err := versions.Create(ctx, map[string]any{"title": "orphan"}); err == nil {
		t.Fatal("a version without a document must be refused")
	}
	row, err := repo.Get(ctx, "DocumentVersion", id)
	if err != nil {
		t.Fatal(err)
	}
	if row["title"] != "Opening hours" {
		t.Fatalf("title = %#v", row["title"])
	}
}

// The client always sends "1" (it reads a document field no write can set):
// the versions of one document are numbered in the order they are archived.
func TestDocumentVersionsAreNumberedPerDocument(t *testing.T) {
	deps, _, ctx := versionDeps(t)
	versions := NewDocumentVersionService(deps)

	archive := func(documentID string) any {
		t.Helper()
		created, err := versions.Create(ctx, map[string]any{"document_id": documentID, "version_number": "1", "title": "Opening hours"})
		if err != nil {
			t.Fatalf("archive version of %s: %v", documentID, err)
		}
		return created["version_number"]
	}
	if first, second := archive("doc-1"), archive("doc-1"); first != "1" || second != "2" {
		t.Fatalf("versions of doc-1 numbered %v then %v, want 1 then 2", first, second)
	}
	if other := archive("doc-2"); other != "1" {
		t.Fatalf("first version of doc-2 numbered %v, want 1", other)
	}
}

// A version is part of a save: it names a document of the caller's company,
// is kept by someone who may edit it, and carries the saver's name.
func TestDocumentVersionNeedsAnEditableDocument(t *testing.T) {
	deps, _, ctx := versionDeps(t)
	versions := NewDocumentVersionService(deps)

	kept, err := versions.Create(ctx, map[string]any{"document_id": "doc-1", "version_number": "0", "created_by_name": "Someone Else"})
	if err != nil {
		t.Fatalf("keep version: %v", err)
	}
	if kept["created_by_name"] != "Amira Haddad" {
		t.Fatalf("created_by_name = %#v, want the saver's account name", kept["created_by_name"])
	}
	if _, err := versions.Create(ctx, map[string]any{"document_id": "doc-elsewhere", "version_number": "0"}); err == nil {
		t.Fatal("a version of a document that is not there must be refused")
	}
	viewer := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u-viewer", TenantID: "t1", CompanyID: "c1", Role: "viewer"})
	if _, err := versions.Create(viewer, map[string]any{"document_id": "doc-1", "version_number": "0"}); err == nil {
		t.Fatal("a reader who may not edit the document must not add versions to it")
	}
}
