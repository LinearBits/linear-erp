package itemunits_test

import (
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func catalog(t *testing.T) plugincaps.CRUDPort {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "cola", "unit_of_measure": "unit", "packaging": map[string]any{
		"additional_packages": []any{
			map[string]any{"package_name": "Case", "units_per_package": 12, "package_price": 20, "package_barcode": "111"},
			map[string]any{"package_name": "Pallet", "units_per_package": 480},
			map[string]any{"package_name": "", "units_per_package": 6, "package_price": 11},
		},
	}})
	repo.Seed("Product", map[string]any{"id": "flour", "unit_of_measure": "kg"})
	repo.Seed("ProductVariant", map[string]any{"id": "big", "product_id": "cola", "additional_packages": json.RawMessage(`[{"package_name":"case","units_per_package":6}]`)})
	for _, unit := range []map[string]any{
		{"id": "u", "name": "Unit", "abbreviation": "unit", "is_base_unit": true, "conversion_factor": 1},
		{"id": "doz", "name": "Dozen", "abbreviation": "doz", "base_unit_id": "u", "conversion_factor": 12},
		{"id": "kg", "name": "Kilogram", "abbreviation": "kg", "is_base_unit": true, "conversion_factor": 1},
		{"id": "g", "name": "Gram", "abbreviation": "g", "base_unit_id": "kg", "conversion_factor": 0.001},
		{"id": "t", "name": "Tonne", "abbreviation": "t", "base_unit_id": "kg", "conversion_factor": 1000, "is_active": false},
	} {
		repo.Seed("UnitOfMeasure", unit)
	}
	return crud.NewCRUDPort(repo)
}

func TestLoad(t *testing.T) {
	cola, big, flour := itemunits.Item{ProductID: "cola"}, itemunits.Item{ProductID: "cola", VariantID: "big"}, itemunits.Item{ProductID: "flour"}
	got, err := itemunits.Load(t.Context(), catalog(t), []itemunits.Item{cola, big, flour, {ProductID: "gone"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("items = %v", got)
	}
	for _, tc := range []struct {
		item itemunits.Item
		name string
		size float64
	}{
		{cola, "CASE", 12}, {cola, "Pallet", 480}, {cola, "doz", 12}, {cola, "Dozen", 12}, {cola, "Gram", 0},
		{big, "Case", 6}, {big, "Pallet", 480}, {flour, "g", 0.001}, {flour, "Tonne", 0}, {flour, "Dozen", 0}, {flour, "Case", 0},
	} {
		if unit, _ := got[tc.item].Find(tc.name); unit.Size != tc.size {
			t.Errorf("%v %s holds %v, want %v", tc.item, tc.name, unit.Size, tc.size)
		}
	}
}

func TestResolve(t *testing.T) {
	port, item := catalog(t), itemunits.Item{ProductID: "cola"}
	p, err := itemunits.Resolve(t.Context(), port, item, packs.Packs{Unit: "case", Quantity: 10})
	if err != nil || p.Unit != "Case" || p.Units() != 120 {
		t.Fatalf("10 cases = %+v %v", p, err)
	}
	if p, err = itemunits.Resolve(t.Context(), port, item, packs.Packs{Unit: "Case", Size: 10, Quantity: 10}); err != nil || p.Units() != 100 {
		t.Fatalf("the size on the line stands: %+v %v", p, err)
	}
	for name, p := range map[string]packs.Packs{
		"another kind": {Unit: "Gram", Quantity: 1}, "no unit": {Quantity: 1}, "below nothing": {Unit: "Case", Quantity: -1},
	} {
		if _, err := itemunits.Resolve(t.Context(), port, item, p); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

func TestDocumentLines(t *testing.T) {
	lines := []any{
		map[string]any{"product_id": "cola", "unit_of_measure": "Case", "pack_quantity": 3, "pack_price": 20},
		map[string]any{"product_id": "cola", "variant_id": "big", "unit_of_measure": "Case", "pack_quantity": 2, "unit_price": 1.5},
		map[string]any{"product_id": "cola", "unit_of_measure": "Case", "units_per_pack": 10, "pack_quantity": 1, "pack_price": 1, "quantity": 10},
		map[string]any{"product_id": "cola", "unit_of_measure": "unit", "quantity": 4, "unit_price": 2},
	}
	if err := itemunits.UnpackLines(t.Context(), catalog(t), lines); err != nil {
		t.Fatal(err)
	}
	if err := itemunits.PriceLines(lines); err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ quantity, pack any }{{36.0, 20.0}, {12.0, 9.0}, {10.0, 1.0}, {4, nil}} {
		line := lines[i].(map[string]any)
		if line["quantity"] != want.quantity || line["pack_price"] != want.pack {
			t.Errorf("line %d = %v", i+1, line)
		}
	}
	if unit := lines[0].(map[string]any)["unit_price"].(float64); unit*36 < 59.99999 {
		t.Errorf("the unit price is not rounded: %v", unit)
	}
	stale := []any{map[string]any{"product_id": "cola", "unit_of_measure": "Case", "pack_quantity": 1, "quantity": 24}}
	if err := itemunits.UnpackLines(t.Context(), catalog(t), stale); err == nil {
		t.Error("a quantity for another pack size must be refused")
	}
}
