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

func TestCommentBelongsToARecordAndOnlyTheAuthorRewritesIt(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	comments := NewCommentService(deps)
	author := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1"})
	other := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u2", TenantID: "t1", CompanyID: "c1"})

	if _, err := comments.Create(author, map[string]any{"content": "hello"}); err == nil {
		t.Fatal("a comment without a record must be refused")
	}
	if _, err := comments.Create(context.Background(), map[string]any{
		"content": "hello", "entity_type": "Task", "entity_id": "task-1",
	}); err == nil {
		t.Fatal("a comment without a signed-in user must be refused")
	}
	created, err := comments.Create(author, map[string]any{
		"content": "  Ship by Friday  ", "entity_type": "Task", "entity_id": "task-1",
		"entity_name": "Follow up", "parent_comment_id": "c-parent",
		"created_by_id": "someone-else", "mentions": []any{map[string]any{"user_id": "u2"}},
	})
	if err != nil {
		t.Fatalf("create comment: %v", err)
	}
	if created["content"] != "Ship by Friday" || created["created_by_id"] != "u1" ||
		created["parent_id"] != "c-parent" || created["linked_entity_name"] != "Follow up" ||
		created["is_edited"] != false {
		t.Fatalf("comment = %#v", created)
	}
	if _, ok := created["entity_name"]; ok {
		t.Fatal("entity_name is not a comment column")
	}
	if _, ok := created["parent_comment_id"]; ok {
		t.Fatal("parent_comment_id is stored as parent_id")
	}
	id := convID(created["id"])
	updated, err := comments.Update(author, id, map[string]any{"content": "Ship Monday"})
	if err != nil {
		t.Fatalf("author edit: %v", err)
	}
	if updated["is_edited"] != true {
		t.Fatalf("is_edited = %#v, want true", updated["is_edited"])
	}
	if _, err := comments.Update(other, id, map[string]any{"content": "rewritten"}); err == nil {
		t.Fatal("another person must not rewrite the comment")
	}
	for _, patch := range []map[string]any{
		{"is_edited": false}, {"edited_at": "1900-01-01T00:00:00Z"},
	} {
		if _, err := comments.Update(other, id, patch); err == nil {
			t.Fatal("another person must not rewrite comment edit metadata")
		}
	}
	updated, err = comments.Update(author, id, map[string]any{
		"content": "Ship Tuesday", "edited_at": "1900-01-01T00:00:00Z", "is_edited": false,
	})
	if err != nil {
		t.Fatalf("author edit with submitted metadata: %v", err)
	}
	if updated["is_edited"] != true || updated["edited_at"] == "1900-01-01T00:00:00Z" {
		t.Fatalf("edit metadata must be recorded by the service: %#v", updated)
	}
	if _, err := comments.Update(other, id, map[string]any{"is_pinned": true}); err != nil {
		t.Fatalf("pin: %v", err)
	}
	if err := comments.Delete(other, id); err == nil {
		t.Fatal("another person must not delete the comment")
	}
	if err := comments.Delete(author, id); err != nil {
		t.Fatalf("author delete: %v", err)
	}
}

func TestCommentIsSignedWithTheAccountNameNotTheRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("User",
		map[string]any{"id": "u1", "tenant_id": "t1", "full_name": " Amira Hassan ", "email": "amira@example.com"},
		map[string]any{"id": "u2", "tenant_id": "t1", "full_name": "", "email": "omar@example.com"},
	)
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	comments := NewCommentService(deps)
	post := func(userID string, extra map[string]any) map[string]any {
		t.Helper()
		ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: userID, TenantID: "t1", CompanyID: "c1"})
		data := map[string]any{"content": "hello", "entity_type": "Task", "entity_id": "task-1"}
		for k, v := range extra {
			data[k] = v
		}
		created, err := comments.Create(ctx, data)
		if err != nil {
			t.Fatalf("create comment as %s: %v", userID, err)
		}
		return created
	}

	if got := post("u1", map[string]any{"user_name": "The CEO"})["user_name"]; got != "Amira Hassan" {
		t.Fatalf("user_name = %#v, want the account name", got)
	}
	if got := post("u2", nil)["user_name"]; got != "omar@example.com" {
		t.Fatalf("user_name = %#v, want the email of an account without a name", got)
	}
	if got, ok := post("u3", map[string]any{"user_name": "Nobody"})["user_name"]; ok {
		t.Fatalf("user_name = %#v, want none for an account that cannot be read", got)
	}
}

func TestNormalizeCommentUpdateAcceptsMatchingBulkID(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Comment", map[string]any{
		"id": "c1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": "Task", "entity_id": "task-1", "content": "orig", "created_by_id": "u1",
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	comments := NewCommentService(deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1"})

	updated, err := comments.Update(ctx, "c1", map[string]any{"id": "c1", "is_pinned": true})
	if err != nil || updated["is_pinned"] != true {
		t.Fatalf("bulk-style matching id update failed: updated=%#v err=%v", updated, err)
	}
	if _, err := comments.Update(ctx, "c1", map[string]any{"id": "other", "is_pinned": true}); err == nil {
		t.Fatal("mismatched id in comment update must be rejected")
	}
}
