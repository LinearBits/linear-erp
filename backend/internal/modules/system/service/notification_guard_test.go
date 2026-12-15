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

func TestNotificationStartsUnreadAndOnlyTheRecipientCanReadIt(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	notes := newNotificationService(deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	created, err := notes.Create(ctx, map[string]any{
		"title": "Heads up", "message": "Workflow finished",
		"type": "alert", "auth_user_id": "u1",
	})
	if err != nil {
		t.Fatalf("workflow create: %v", err)
	}
	if created["is_read"] != false {
		t.Fatalf("is_read = %#v, want false", created["is_read"])
	}
	id := convID(created["id"])

	if _, err := notes.Create(ctx, map[string]any{
		"title": "Already read", "message": "no", "is_read": true, "auth_user_id": "u1",
	}); err == nil {
		t.Fatal("a notification must not be created already read")
	}
	if _, err := notes.Create(ctx, map[string]any{
		"message": "missing title", "auth_user_id": "u1",
	}); err == nil {
		t.Fatal("a notification without a title must be refused")
	}
	if _, err := notes.Create(ctx, map[string]any{
		"title": "System", "message": "no", "is_system": true, "auth_user_id": "u1",
	}); err == nil {
		t.Fatal("a notification must not be marked system")
	}
	if _, err := notes.Create(ctx, map[string]any{
		"title": "Status", "message": "no", "status": "pending", "auth_user_id": "u1",
	}); err == nil {
		t.Fatal("a notification must not take a status")
	}

	recipient := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1"})
	if _, err := notes.Update(recipient, id, map[string]any{"is_read": true, "read_at": "now"}); err != nil {
		t.Fatalf("recipient mark read: %v", err)
	}
	other := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u2", TenantID: "t1", CompanyID: "c1"})
	if _, err := notes.Update(other, id, map[string]any{"is_read": true}); err == nil {
		t.Fatal("another person must not mark the notification read")
	}
	if _, err := notes.Update(recipient, id, map[string]any{"title": "rewritten"}); err == nil {
		t.Fatal("a save must not rewrite the notification")
	}
	if err := notes.Delete(other, id); err == nil {
		t.Fatal("another person must not delete the notification")
	}
	if _, err := notes.Archive(recipient, id); err == nil {
		t.Fatal("a notification must not be archived")
	}
	if err := notes.Delete(recipient, id); err != nil {
		t.Fatalf("recipient delete: %v", err)
	}
}
