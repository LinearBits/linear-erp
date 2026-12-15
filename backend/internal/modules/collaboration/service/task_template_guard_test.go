package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTaskTemplateIsActiveAndCannotSetStatus(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	templates := NewTaskTemplateService(deps)
	ctx := context.Background()

	if _, err := templates.Create(ctx, map[string]any{"name": "Planted", "status": "active"}); err == nil {
		t.Fatal("a status must be refused")
	}
	if _, err := templates.Create(ctx, map[string]any{"name": "Bad default", "default_status": "cancelled"}); err == nil {
		t.Fatal("an unknown default status must be refused")
	}
	created, err := templates.Create(ctx, map[string]any{"name": "Follow up"})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	if created["is_active"] != true {
		t.Fatalf("is_active = %#v, want true", created["is_active"])
	}
	if created["default_status"] != "todo" {
		t.Fatalf("default_status = %#v, want todo", created["default_status"])
	}
	updated, err := templates.Update(ctx, convID(created["id"]), map[string]any{"is_active": false, "usage_count": 1})
	if err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if updated["is_active"] != false {
		t.Fatalf("is_active = %#v, want false", updated["is_active"])
	}
}
