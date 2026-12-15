package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestNormalizeTicketCreate(t *testing.T) {
	data := map[string]any{"subject": "Printer offline"}
	if err := NormalizeTicketCreate(context.Background(), data); err != nil {
		t.Fatalf("NormalizeTicketCreate: %v", err)
	}
	if data["status"] != "open" {
		t.Fatalf("expected default status open, got %v", data["status"])
	}
	if err := NormalizeTicketCreate(context.Background(), map[string]any{"subject": "x", "status": "done"}); err == nil {
		t.Fatal("expected invalid status to fail")
	}
	if err := NormalizeTicketCreate(context.Background(), map[string]any{"subject": "Done", "status": "closed"}); err == nil {
		t.Fatal("expected a ticket created as closed to fail")
	}
	if err := NormalizeTicketCreate(context.Background(), map[string]any{"subject": "Done", "priority": "critical"}); err == nil {
		t.Fatal("expected unknown priority to fail")
	}
	priority := map[string]any{"subject": "Printer", "priority": " HIGH "}
	if err := NormalizeTicketCreate(context.Background(), priority); err != nil {
		t.Fatalf("priority: %v", err)
	}
	if priority["priority"] != "high" || priority["status"] != "open" {
		t.Fatalf("normalized %#v", priority)
	}
}

func TestTicketCommentAuthorIsTheCaller(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "user-a"})

	created := map[string]any{"ticket_id": "t-1", "body": "hi", "author_id": "user-b"}
	if err := NormalizeTicketCommentCreate(ctx, created); err != nil {
		t.Fatalf("create: %v", err)
	}
	if created["author_id"] != "user-a" {
		t.Fatalf("author_id = %v, want the caller user-a", created["author_id"])
	}

	updated := map[string]any{"body": "edited", "author_id": "user-b"}
	if err := NormalizeTicketCommentUpdate(ctx, updated); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, ok := updated["author_id"]; ok {
		t.Fatal("update must not change author_id")
	}
}

func TestNormalizeTicketUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Resolved"}
	if err := NormalizeTicketUpdate(ctx, data); err != nil {
		t.Fatalf("expected partial update success, got %v", err)
	}
	if data["status"] != "resolved" {
		t.Fatalf("expected status resolved, got %v", data["status"])
	}
	if _, ok := data["subject"]; ok {
		t.Fatal("expected subject not to be injected")
	}

	blank := map[string]any{"subject": " "}
	if err := NormalizeTicketUpdate(ctx, blank); err == nil {
		t.Fatal("expected blank subject to fail")
	}
	if err := NormalizeTicketUpdate(ctx, map[string]any{"priority": "critical"}); err == nil {
		t.Fatal("expected unknown priority to fail")
	}
}

func TestNormalizeTicketCommentUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Archived"}
	if err := NormalizeTicketCommentUpdate(ctx, data); err != nil {
		t.Fatalf("expected partial update success, got %v", err)
	}
	if data["status"] != "archived" {
		t.Fatalf("expected status archived, got %v", data["status"])
	}
	if _, ok := data["ticket_id"]; ok {
		t.Fatal("expected ticket_id not to be injected")
	}

	blank := map[string]any{"body": " "}
	if err := NormalizeTicketCommentUpdate(ctx, blank); err == nil {
		t.Fatal("expected blank body to fail")
	}
}
