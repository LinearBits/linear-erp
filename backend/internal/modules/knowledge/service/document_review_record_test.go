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

// The author and the review record are written by the server: a client could
// name someone else as the author, backdate a submission, or rewrite the
// reviewer's notes outside a review.
func TestDocumentAuthorAndReviewRecordAreServerWritten(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("User",
		map[string]any{"id": "writer", "tenant_id": "t1", "full_name": "Wanda Writer"},
		map[string]any{"id": "reviewer", "tenant_id": "t1", "email": "rita@example.com"},
	)
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	docs := NewDocumentService(deps)
	writer := tenant.WithScope(context.Background(), tenant.Scope{UserID: "writer", TenantID: "t1", CompanyID: "c1"})
	reviewer := tenant.WithScope(context.Background(), tenant.Scope{UserID: "reviewer", TenantID: "t1", CompanyID: "c1"})
	outsider := tenant.WithScope(context.Background(), tenant.Scope{UserID: "support-session", TenantID: "t1", CompanyID: "c1"})

	created, err := docs.Create(writer, map[string]any{
		"title": "Till", "author_id": "reviewer", "author_name": "Rita", "review_notes": "looks fine",
		"reviewed_by_name": "Rita", "submitted_date": "2020-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created["author_id"] != "writer" || created["author_name"] != "Wanda Writer" ||
		created["review_notes"] != nil || created["reviewed_by_name"] != nil || created["submitted_date"] != nil {
		t.Fatalf("created = %#v", created)
	}
	id := convID(created["id"])
	if _, err := docs.Update(writer, id, map[string]any{"author_id": "reviewer", "review_notes": "approved by me"}); err != nil {
		t.Fatalf("save echoing review fields: %v", err)
	}
	stored, _ := repo.Get(writer, "Document", id)
	if stored["author_id"] != "writer" || stored["review_notes"] != nil {
		t.Fatalf("a save rewrote the author or the review notes: %#v", stored)
	}

	submitted, err := docs.Update(writer, id, map[string]any{"approval_status": "pending_review"})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if submitted["submitted_date"] == nil {
		t.Fatalf("submitted_date not recorded: %#v", submitted)
	}
	changes, err := docs.Update(reviewer, id, map[string]any{"approval_status": "changes_requested", "review_notes": "  Add the till code  "})
	if err != nil {
		t.Fatalf("request changes: %v", err)
	}
	if changes["review_notes"] != "Add the till code" || changes["reviewed_by_name"] != "rita@example.com" {
		t.Fatalf("review record = %#v", changes)
	}
	if _, err := docs.Update(writer, id, map[string]any{"approval_status": "pending_review"}); err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	approved, err := docs.Update(reviewer, id, map[string]any{"approval_status": "approved"})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved["review_notes"] != nil || approved["status"] != "published" {
		t.Fatalf("an approval without notes keeps the earlier request's notes: %#v", approved)
	}

	// A support session is not a user of the workspace: nobody is named author.
	support, err := docs.Create(outsider, map[string]any{"title": "Help", "author_id": "writer"})
	if err != nil {
		t.Fatalf("create from a support session: %v", err)
	}
	if _, named := support["author_id"]; named && support["author_id"] != nil {
		t.Fatalf("author_id = %#v, want none", support["author_id"])
	}
}
