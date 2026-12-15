package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestUnitSaveUsesActiveFlag(t *testing.T) {
	svc := &DefaultService{repo: crud.NewCRUDPort(testutil.NewMockEntityRepository())}
	data := map[string]any{"name": "  Each  ", "abbreviation": " ea "}
	if err := svc.normalizeUnitCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "Each" || data["abbreviation"] != "ea" || data["is_active"] != true || data["uom_type"] != "quantity" || data["is_base_unit"] != true || data["conversion_factor"] != 1.0 {
		t.Fatalf("normalized = %#v", data)
	}
	if err := svc.normalizeUnitCreate(context.Background(), map[string]any{
		"name": "Broken", "abbreviation": "br", "is_base_unit": false,
	}); err == nil {
		t.Fatal("a derived unit without a base must be refused")
	}
	if err := svc.normalizeUnitCreate(context.Background(), map[string]any{"name": "Each", "abbreviation": "ea", "status": "active"}); err == nil {
		t.Fatal("status must be refused")
	}
	if err := svc.normalizeUnitCreate(context.Background(), map[string]any{"name": "Each", "abbreviation": "ea", "uom_type": "currency"}); err == nil {
		t.Fatal("unknown type must be refused")
	}
}

func TestUnitConversionStaysOnABaseUnit(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("UnitOfMeasure", map[string]any{"id": "kg", "name": "Kilogram", "uom_type": "weight", "is_base_unit": true})
	mock.Seed("UnitOfMeasure", map[string]any{"id": "m", "name": "Meter", "uom_type": "length", "is_base_unit": true})
	mock.Seed("UnitOfMeasure", map[string]any{"id": "g", "name": "Gram", "uom_type": "weight", "is_base_unit": false, "base_unit_id": "kg"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()

	base := map[string]any{"name": "Tonne", "abbreviation": "t", "uom_type": "weight", "is_base_unit": true, "base_unit_id": "g", "conversion_factor": 1000}
	if err := svc.normalizeUnitCreate(ctx, base); err != nil {
		t.Fatal(err)
	}
	if base["base_unit_id"] != nil || base["conversion_factor"] != 1.0 {
		t.Fatalf("base unit = %#v", base)
	}

	gram := map[string]any{"name": "Milligram", "abbreviation": "mg", "uom_type": "weight", "base_unit_id": "kg", "conversion_factor": 0.000001}
	if err := svc.normalizeUnitCreate(ctx, gram); err != nil {
		t.Fatal(err)
	}
	if gram["base_unit_name"] != "Kilogram" {
		t.Fatalf("base name = %#v", gram["base_unit_name"])
	}
	if err := svc.normalizeUnitCreate(ctx, map[string]any{
		"name": "Unmeasured", "abbreviation": "um", "uom_type": "weight", "base_unit_id": "kg",
	}); err == nil {
		t.Fatal("a derived unit without a conversion factor must be refused")
	}
	if err := svc.normalizeUnitUpdate(ctx, "g", map[string]any{"base_unit_id": "g"}); err == nil {
		t.Fatal("a unit cannot be its own base")
	}
	if err := svc.normalizeUnitUpdate(ctx, "g", map[string]any{"base_unit_id": "m"}); err == nil {
		t.Fatal("a unit cannot convert across types")
	}
	if err := svc.normalizeUnitUpdate(ctx, "g", map[string]any{"conversion_factor": 0}); err == nil {
		t.Fatal("a conversion factor must be greater than zero")
	}
}

// A save may carry one field of the conversion (flag, base, factor): the rule
// is checked against the stored rest of the unit.
func TestUnitConversionPatchUsesTheStoredUnit(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("UnitOfMeasure", map[string]any{"id": "kg", "name": "Kilogram", "uom_type": "weight", "is_base_unit": true, "conversion_factor": 1.0})
	mock.Seed("UnitOfMeasure", map[string]any{"id": "lb", "name": "Pound", "uom_type": "weight", "is_base_unit": true, "conversion_factor": 1.0})
	mock.Seed("UnitOfMeasure", map[string]any{"id": "g", "name": "Gram", "uom_type": "weight", "is_base_unit": false, "base_unit_id": "kg", "conversion_factor": 0.001})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()

	if err := svc.normalizeUnitUpdate(ctx, "kg", map[string]any{"conversion_factor": 5.0}); err == nil {
		t.Fatal("a base unit's factor stays 1")
	}
	if err := svc.normalizeUnitUpdate(ctx, "kg", map[string]any{"conversion_factor": 1}); err != nil {
		t.Fatalf("a base unit's factor of 1: %v", err)
	}
	if err := svc.normalizeUnitUpdate(ctx, "g", map[string]any{"conversion_factor": 0.002}); err != nil {
		t.Fatalf("a derived unit's factor: %v", err)
	}

	moved := map[string]any{"base_unit_id": "lb"}
	if err := svc.normalizeUnitUpdate(ctx, "g", moved); err != nil {
		t.Fatalf("moving a derived unit to another base keeps its stored factor: %v", err)
	}
	if moved["base_unit_name"] != "Pound" || moved["is_base_unit"] != false {
		t.Fatalf("moved unit = %#v", moved)
	}

	if err := svc.normalizeUnitUpdate(ctx, "lb", map[string]any{"base_unit_id": "kg"}); err == nil {
		t.Fatal("a base unit given a base needs its conversion factor")
	}
	derived := map[string]any{"base_unit_id": "kg", "conversion_factor": 0.4536}
	if err := svc.normalizeUnitUpdate(ctx, "lb", derived); err != nil {
		t.Fatalf("a base unit given a base and a factor: %v", err)
	}
	if derived["is_base_unit"] != false {
		t.Fatalf("a unit given a base must stop being a base unit: %#v", derived)
	}
}
