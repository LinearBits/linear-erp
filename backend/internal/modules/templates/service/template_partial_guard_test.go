package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTemplatePartialRefusesGenericWrites(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	partials := NewTemplatePartialService(deps)
	ctx := context.Background()
	payload := map[string]any{"name": "header", "content": "<script>replaced</script>"}
	if _, err := partials.Create(ctx, payload); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := partials.Update(ctx, "partial-1", payload); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := partials.Delete(ctx, "partial-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	rows, _, err := repo.List(ctx, "TemplatePartial", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("partials stored = %d, want 0", len(rows))
	}
}
