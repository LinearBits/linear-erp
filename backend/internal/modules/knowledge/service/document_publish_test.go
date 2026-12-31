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

// The approval stands for the text the reviewer read. When the author changes it
// the article waits for a review again, and stays in the knowledge base until a
// reviewer turns the new text down.
func TestDocumentTextIsReviewedAgainWhenItsAuthorChangesIt(t *testing.T) {
	steps := []struct {
		name, by, status, approval string
		save                       map[string]any
		refused                    bool
	}{
		{name: "a non-author editor changes a word", by: "reviewer", save: map[string]any{"content": "steep well"}, status: "published", approval: "pending_review"},
		{name: "the reviewer approves the edited text", by: "reviewer", save: map[string]any{"approval_status": "approved"}, status: "published", approval: "approved"},
		{name: "the author changes its category", by: "author", save: map[string]any{"category": "Drinks", "content": "steep well", "approval_status": "approved", "status": "published"}, status: "published", approval: "approved"},
		{name: "the author changes the text", by: "author", save: map[string]any{"content": "do not steep"}, status: "published", approval: "pending_review"},
		{name: "the author approves it", by: "author", save: map[string]any{"approval_status": "approved"}, refused: true, status: "published", approval: "pending_review"},
		{name: "the reviewer approves it", by: "reviewer", save: map[string]any{"approval_status": "approved"}, status: "published", approval: "approved"},
		{name: "the author changes the title", by: "author", save: map[string]any{"title": "Green tea"}, status: "published", approval: "pending_review"},
		{name: "the reviewer turns it down", by: "reviewer", save: map[string]any{"approval_status": "changes_requested"}, status: "draft", approval: "changes_requested"},
		{name: "the author publishes it", by: "author", save: map[string]any{"status": "published"}, refused: true, status: "draft", approval: "changes_requested"},
	}
	docs, as := knowledgeArticle(t, "published", "approved")
	for _, step := range steps {
		if _, err := docs.Update(as(step.by), "d1", step.save); (err != nil) != step.refused {
			t.Fatalf("%s: %v, refused want %v", step.name, err, step.refused)
		}
		row, err := docs.Get(as(step.by), "d1")
		if err != nil || row["status"] != step.status || row["approval_status"] != step.approval {
			t.Fatalf("%s: %v / %v (%v), want %s / %s", step.name, row["status"], row["approval_status"], err, step.status, step.approval)
		}
	}
}

// An approved article that waits for its day can be published on that day,
// by a person or by a workflow.
func TestApprovedDocumentIsPublishedLater(t *testing.T) {
	docs, as := knowledgeArticle(t, "scheduled", "approved")
	if _, err := docs.Update(as("author"), "d1", map[string]any{"status": "published", "content": "something else"}); err == nil {
		t.Fatal("a text nobody approved was published")
	}
	row, err := docs.Update(as("author"), "d1", map[string]any{"status": "published"})
	if err != nil || row["status"] != "published" {
		t.Fatalf("publishing an approved article: %v (%v)", row["status"], err)
	}

	docs, as = knowledgeArticle(t, "scheduled", "draft")
	if _, err := docs.Update(as("author"), "d1", map[string]any{"status": "published"}); err == nil {
		t.Fatal("a draft nobody approved was published")
	}
}

func knowledgeArticle(t *testing.T, status, approval string) (*crud.CompositeService, func(user string) context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Document", map[string]any{
		"id": "d1", "tenant_id": "t1", "company_id": "c1", "title": "Tea", "content": "steep",
		"status": status, "approval_status": approval, "author_id": "author",
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	return NewDocumentService(deps), func(user string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{UserID: user, TenantID: "t1", CompanyID: "c1"})
	}
}
