package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestImportHistoryFollowsTheWizard(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	history := NewImportHistoryService(deps)
	ctx := context.Background()

	if _, err := history.Create(ctx, map[string]any{"status": "completed", "successful_records": 10}); err == nil {
		t.Fatal("a completed import must not be created")
	}
	created, err := history.Create(ctx, map[string]any{"import_type": "product", "file_name": "products.csv"})
	if err != nil {
		t.Fatalf("start import: %v", err)
	}
	if created["status"] != "pending" {
		t.Fatalf("status = %#v, want pending", created["status"])
	}
	id, _ := created["id"].(string)
	if _, err := history.Update(ctx, id, map[string]any{"status": "completed"}); err == nil {
		t.Fatal("a pending import cannot be marked completed")
	}
	if _, err := history.Update(ctx, id, map[string]any{"status": "in_progress"}); err != nil {
		t.Fatalf("start progress: %v", err)
	}
	if _, err := history.Update(ctx, id, map[string]any{"processed_records": 2}); err != nil {
		t.Fatalf("progress update: %v", err)
	}
	if _, err := history.Update(ctx, id, map[string]any{"status": "completed", "successful_records": 2}); err != nil {
		t.Fatalf("complete import: %v", err)
	}
	if _, err := history.Update(ctx, id, map[string]any{"status": "rolled_back"}); err != nil {
		t.Fatalf("roll back: %v", err)
	}
	if err := history.Delete(ctx, id); err == nil {
		t.Fatal("a history row must not be deleted")
	}
}
