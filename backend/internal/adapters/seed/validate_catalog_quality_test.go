package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSeedJSONFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func TestValidateCatalogAndStaffQuality_RejectsBadEntries(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		profile string
		rel     string
		body    string
		wantErr string
	}{
		{
			name:    "category whitespace",
			profile: "development",
			rel:     "development/catalog/categories.json",
			body:    `[{"id":"c1","code":"1","name":"  Spices"}]`,
			wantErr: "leading or trailing whitespace",
		},
		{
			name:    "placeholder category",
			profile: "development",
			rel:     "development/catalog/categories.json",
			body:    `[{"id":"c1","code":"1","name":"package added"}]`,
			wantErr: "placeholder category name",
		},
		{
			name:    "copy product",
			profile: "development",
			rel:     "development/catalog/products.json",
			body:    `[{"id":"p1","name":"Jeans (Copy)","category_id":"c1","category_ids":["c1"]}]`,
			wantErr: "duplicate/test product name",
		},
		{
			name:    "category_ids mismatch",
			profile: "development",
			rel:     "development/catalog/products.json",
			body:    `[{"id":"p1","name":"Cardamom","category_id":"c2","category_ids":["c1"]}]`,
			wantErr: "missing from category_ids",
		},
		{
			name:    "zero price variant",
			profile: "development",
			rel:     "development/catalog/product_variants.json",
			body:    `[{"id":"v1","company_id":"co1","sku":"SKU-1","price":0}]`,
			wantErr: "variant price must be > 0",
		},
		{
			name:    "missing variant sku",
			profile: "development",
			rel:     "development/catalog/product_variants.json",
			body:    `[{"id":"v1","company_id":"co1","sku":"","price":10}]`,
			wantErr: "variant sku is required",
		},
		{
			name:    "underscore attribute code",
			profile: "development",
			rel:     "development/catalog/product_attributes.json",
			body:    `[{"id":"a1","attribute_code":"_____","attribute_name":"Flavor"}]`,
			wantErr: "underscores only",
		},
		{
			name:    "production test employee",
			profile: "production",
			rel:     "production/hr/employees.json",
			body:    `[{"id":"e1","email":"test.cashier@linearbits.com","last_name":"Cashier"}]`,
			wantErr: "must not exist in production seed",
		},
		{
			name:    "production placeholder last name",
			profile: "production",
			rel:     "production/hr/employees.json",
			body:    `[{"id":"e1","email":"mai@linearbits.com","last_name":"Employee"}]`,
			wantErr: "placeholder last_name",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeSeedJSONFile(t, dir, tc.rel, tc.body)
			err := validateCatalogAndStaffQuality(dir, tc.profile)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got err=%v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateCatalogAndStaffQuality_AcceptsCleanSeed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeSeedJSONFile(t, dir, "production/catalog/categories.json", `[{"id":"c1","code":"PANTS","name":"بناطيل"}]`)
	writeSeedJSONFile(t, dir, "production/catalog/products.json", `[{"id":"p1","name":"بنطلون جينز","category_id":"c1","category_ids":["c1"]}]`)
	writeSeedJSONFile(t, dir, "production/catalog/product_variants.json", `[{"id":"v1","company_id":"co1","sku":"P1-V01","price":450}]`)
	writeSeedJSONFile(t, dir, "production/catalog/product_attributes.json", `[{"id":"a1","attribute_code":"size","attribute_name":"Size","name":"Size"}]`)
	writeSeedJSONFile(t, dir, "production/hr/employees.json", `[{"id":"e1","email":"mai@linearbits.com","first_name":"Mai","last_name":"Mahmoud"}]`)
	if err := validateCatalogAndStaffQuality(dir, "production"); err != nil {
		t.Fatalf("unexpected error for clean seed: %v", err)
	}
}
