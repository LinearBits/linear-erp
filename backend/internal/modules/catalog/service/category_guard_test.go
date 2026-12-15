package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCategorySaveUsesActiveFlag(t *testing.T) {
	svc := &DefaultService{repo: crud.NewCRUDPort(testutil.NewMockEntityRepository())}
	data := map[string]any{"name": "  Grocery  "}
	if err := svc.normalizeCategoryCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "Grocery" || data["is_active"] != true {
		t.Fatalf("normalized = %#v", data)
	}
	if err := svc.normalizeCategoryCreate(context.Background(), map[string]any{"name": "A", "status": "active"}); err == nil {
		t.Fatal("status must be refused")
	}
	off := map[string]any{"name": "Seasonal", "is_active": false}
	if err := svc.normalizeCategoryCreate(context.Background(), off); err != nil {
		t.Fatal(err)
	}
	if off["is_active"] != false {
		t.Fatalf("is_active = %#v", off["is_active"])
	}
	if err := svc.normalizeCategoryUpdate(context.Background(), "c1", map[string]any{"is_active": "yes"}); err == nil {
		t.Fatal("is_active must be a bool")
	}
}

func TestCategoryParentCannotCycle(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Category", map[string]any{"id": "root", "name": "Root"})
	mock.Seed("Category", map[string]any{"id": "child", "name": "Child", "parent_id": "root"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()
	if err := svc.normalizeCategoryUpdate(ctx, "root", map[string]any{"parent_id": "child"}); err == nil {
		t.Fatal("a parent cannot move under its child")
	}
	if err := svc.normalizeCategoryUpdate(ctx, "child", map[string]any{"parent_id": "child"}); err == nil {
		t.Fatal("a category cannot be its own parent")
	}
	if err := svc.normalizeCategoryUpdate(ctx, "child", map[string]any{"parent_id": "missing"}); err == nil {
		t.Fatal("a missing parent must be refused")
	}
	if err := svc.normalizeCategoryUpdate(ctx, "child", map[string]any{"name": "  Child 2  "}); err != nil {
		t.Fatal(err)
	}
}

// A category products are filed under, or with subcategories, is not deleted.
func TestRefuseCategoryInUse(t *testing.T) {
	repo := &stubCatalogEntityRepo{list: map[string][]map[string]any{
		"Product":  {{"id": "p1", "category_id": "used"}},
		"Category": {{"id": "child", "parent_id": "parent"}},
	}}
	svc := &DefaultService{repo: repo}
	ctx := context.Background()
	for _, id := range []string{"used", "parent"} {
		if err := svc.refuseCategoryInUse(ctx, id); !apperr.IsConflict(err) {
			t.Fatalf("%s: want conflict, got %v", id, err)
		}
	}
	if err := svc.refuseCategoryInUse(ctx, "empty"); err != nil {
		t.Fatalf("unused category: %v", err)
	}
}
