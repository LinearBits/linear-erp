package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDuplicateBrandAndUnitNamesAreRefused(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Brand", map[string]any{"id": "b1", "company_id": "c1", "name": "Acme", "code": "ACME"})
	mock.Seed("Brand", map[string]any{"id": "b2", "company_id": "c1", "name": "Old", "archived": true})
	mock.Seed("UnitOfMeasure", map[string]any{"id": "kg", "company_id": "c1", "name": "Kilogram", "abbreviation": "kg", "code": "KG"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()

	for name, data := range map[string]map[string]any{
		"brand name": {"company_id": "c1", "name": " acme "},
		"brand code": {"company_id": "c1", "name": "Other", "code": "acme"},
	} {
		if err := svc.rejectDuplicateFields(ctx, "Brand", "", data, brandUniqueFields); !apperr.IsConflict(err) {
			t.Fatalf("%s: err = %v, want conflict", name, err)
		}
	}
	if err := svc.rejectDuplicateFields(ctx, "Brand", "b1", map[string]any{"company_id": "c1", "name": "Acme"}, brandUniqueFields); err != nil {
		t.Fatalf("saving a brand under its own name: %v", err)
	}
	if err := svc.rejectDuplicateFields(ctx, "Brand", "", map[string]any{"company_id": "c1", "name": "Old"}, brandUniqueFields); err != nil {
		t.Fatalf("an archived brand's name is free again: %v", err)
	}
	if err := svc.normalizeUnitCreate(ctx, map[string]any{"company_id": "c1", "name": "Kilo", "abbreviation": "KG", "uom_type": "weight", "is_base_unit": true}); !apperr.IsConflict(err) {
		t.Fatalf("unit abbreviation: err = %v, want conflict", err)
	}
}

func TestDuplicateCategoryNameIsRefusedUnderTheSameParent(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Category", map[string]any{"id": "drinks", "company_id": "c1", "name": "Drinks"})
	mock.Seed("Category", map[string]any{"id": "cold", "company_id": "c1", "name": "Cold", "parent_id": "drinks"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()

	if err := svc.normalizeCategoryCreate(ctx, map[string]any{"company_id": "c1", "name": "drinks"}); !apperr.IsConflict(err) {
		t.Fatalf("same name at the top: err = %v, want conflict", err)
	}
	if err := svc.normalizeCategoryCreate(ctx, map[string]any{"company_id": "c1", "name": "Cold"}); err != nil {
		t.Fatalf("same name under another parent: %v", err)
	}
	if err := svc.normalizeCategoryUpdate(ctx, "cold", map[string]any{"name": "Cold"}); err != nil {
		t.Fatalf("saving a category under its own name: %v", err)
	}
}

func TestDuplicateProductNameIsRefused(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{"id": "p1", "company_id": "c1", "name": "Cola 330ml"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()
	if err := svc.rejectDuplicateFields(ctx, "Product", "", map[string]any{"company_id": "c1", "name": "COLA 330ML"}, productUniqueFields); !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want conflict", err)
	}
	if err := svc.rejectDuplicateFields(ctx, "Product", "", map[string]any{"company_id": "c2", "name": "Cola 330ml"}, productUniqueFields); err != nil {
		t.Fatalf("another company may use the name: %v", err)
	}
}
