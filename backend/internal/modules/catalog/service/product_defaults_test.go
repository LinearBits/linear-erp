package service

import (
	"context"
	"regexp"
	"strconv"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestApplyProductTypeDefaults(t *testing.T) {
	standard := map[string]any{"name": "Mug"}
	applyProductTypeDefaults(standard)
	if standard["product_type"] != "standard" || standard["unit_of_measure"] != "unit" || standard["track_inventory"] != true {
		t.Fatalf("standard defaults = %v", standard)
	}

	service := map[string]any{"name": "Fitting", "product_type": "service"}
	applyProductTypeDefaults(service)
	if service["unit_of_measure"] != "hour" {
		t.Fatalf("service unit = %v, want hour", service["unit_of_measure"])
	}

	for _, kind := range []string{"service", "Digital"} {
		data := map[string]any{"name": "Fitting", "product_type": kind}
		applyProductTypeDefaults(data)
		if data["track_inventory"] != false {
			t.Fatalf("%s keeps stock: %v", kind, data)
		}
	}

	chosen := map[string]any{"name": "Rice", "product_type": "standard", "unit_of_measure": "kg", "track_inventory": false}
	applyProductTypeDefaults(chosen)
	if chosen["unit_of_measure"] != "kg" || chosen["track_inventory"] != false {
		t.Fatalf("defaults overwrote chosen values: %v", chosen)
	}
}

func TestSkuToken(t *testing.T) {
	for in, want := range map[string]string{"Black pepper": "BLAC", "t-shirt": "TSHI", "فلفل أسود": "", "12 oz": "12OZ"} {
		if got := skuToken(in); got != want {
			t.Errorf("skuToken(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultProductSKU(t *testing.T) {
	svc := &DefaultService{repo: crud.NewCRUDPort(testutil.NewMockEntityRepository())}
	ctx := context.Background()

	named := map[string]any{"company_id": "c1", "name": "Black pepper"}
	if err := svc.defaultProductSKU(ctx, named); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^BLAC-[A-Z2-9]{4}$`).MatchString(named["sku"].(string)) {
		t.Fatalf("sku = %v", named["sku"])
	}

	arabic := map[string]any{"company_id": "c1", "name": "فلفل"}
	if err := svc.defaultProductSKU(ctx, arabic); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^PRD-`).MatchString(arabic["sku"].(string)) {
		t.Fatalf("sku = %v", arabic["sku"])
	}

	typed := map[string]any{"company_id": "c1", "name": "Mug", "sku": "MUG-1"}
	if err := svc.defaultProductSKU(ctx, typed); err != nil || typed["sku"] != "MUG-1" {
		t.Fatalf("typed sku changed: %v %v", typed["sku"], err)
	}
}

func TestVariantDefaultsFromProduct(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{"id": "p1", "company_id": "c1", "name": "Tee", "sku": "TEE", "cost_price": 60.0})
	mock.Seed("ProductVariant", map[string]any{"id": "v0", "company_id": "c1", "product_id": "p1", "name": "Tee - M / Red", "sku": "TEE-RED-M"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()

	data := map[string]any{
		"company_id": "c1",
		"product_id": "p1",
		"attributes": map[string]any{"Size": "M", "Colour": "Red"},
	}
	if err := svc.variantDefaultsFromProduct(ctx, data); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "Tee - Red / M" {
		t.Errorf("name = %v", data["name"])
	}
	if data["sku"] != "TEE-RED-M-2" {
		t.Errorf("sku = %v, want the next free one", data["sku"])
	}
	if data["cost_price"] != 60.0 {
		t.Errorf("cost = %v", data["cost_price"])
	}

	own := map[string]any{"company_id": "c1", "product_id": "p1", "name": "Tee XL", "sku": "TEE-XL", "cost_price": 70.0}
	if err := svc.variantDefaultsFromProduct(ctx, own); err != nil {
		t.Fatal(err)
	}
	if own["name"] != "Tee XL" || own["sku"] != "TEE-XL" || own["cost_price"] != 70.0 {
		t.Errorf("variant's own values changed: %v", own)
	}
}

func TestDefaultProductBarcode(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("SystemSetting", map[string]any{"id": "s1", "company_id": "c2", "category": "inventory", "setting_key": "barcode_prefix", "setting_value": "6221"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()
	valid := func(code string) bool {
		return len(code) == 13 && strconv.Itoa(ean13CheckDigit(code[:12])) == code[12:]
	}

	single := map[string]any{"company_id": "c1", "name": "Mug", "product_type": "standard"}
	if err := svc.defaultProductBarcode(ctx, single); err != nil {
		t.Fatal(err)
	}
	if code, _ := single["barcode"].(string); !regexp.MustCompile(`^04\d{11}$`).MatchString(code) || !valid(code) {
		t.Fatalf("barcode = %v", single["barcode"])
	}

	prefixed := map[string]any{"company_id": "c2", "name": "Cup", "product_type": "standard"}
	if err := svc.defaultProductBarcode(ctx, prefixed); err != nil {
		t.Fatal(err)
	}
	if code, _ := prefixed["barcode"].(string); !regexp.MustCompile(`^6221\d{9}$`).MatchString(code) || !valid(code) {
		t.Fatalf("company-prefixed barcode = %v", prefixed["barcode"])
	}

	for name, data := range map[string]map[string]any{
		"variant style": {"company_id": "c1", "name": "Tee", "product_type": "variant"},
		"service":       {"company_id": "c1", "name": "Delivery", "product_type": "service"},
		"typed":         {"company_id": "c1", "name": "Tea", "product_type": "standard", "barcode": "123"},
		"listed":        {"company_id": "c1", "name": "Rice", "product_type": "standard", "barcodes": []any{"999"}},
	} {
		before := data["barcode"]
		if err := svc.defaultProductBarcode(ctx, data); err != nil || data["barcode"] != before {
			t.Errorf("%s: barcode = %v, want %v (err %v)", name, data["barcode"], before, err)
		}
	}
}

// A variant SKU starts with the product's whole SKU and keeps each option value
// readable: TSHIRT-S-BLACK, not TSHI-S-BLAC.
func TestVariantSKUKeepsTheProductSKUWhole(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{"id": "p1", "company_id": "c1", "name": "Cotton T-shirt", "sku": "tshirt", "cost_price": 95.0})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	data := map[string]any{"company_id": "c1", "product_id": "p1", "attributes": map[string]any{"Colour": "Black", "Size": "S"}}
	if err := svc.variantDefaultsFromProduct(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["sku"] != "TSHIRT-BLACK-S" {
		t.Fatalf("sku = %v", data["sku"])
	}
	if got := variantSKUBase(" rs linen_1 "); got != "RS-LINEN-1" {
		t.Fatalf("variantSKUBase = %q", got)
	}
}
