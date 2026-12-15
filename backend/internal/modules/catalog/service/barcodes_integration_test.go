//go:build integration

package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestBarcodeValidationUsesEveryRegisteredAlias(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	tenantID, companyID := uuid.NewString(), "barcodes-"+uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	productID, variantID := "p-"+companyID, "v-"+companyID
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Barcode Test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Barcode Test', 'USD')`, companyID, tenantID)
	exec(`INSERT INTO products (id, tenant_id, company_id, name, upc, barcodes, packaging) VALUES ($1, $2::uuid, $3, 'Tea', 'UPC-ONE', ARRAY['ALT-ONE'], '{"package_barcode":"PACK-ONE"}')`, productID, tenantID, companyID)
	exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, additional_packages) VALUES ($1, $2::uuid, $3, $4, 'Mint', 'MINT-SKU', '[{"barcode":"PACK-MINT"}]')`, variantID, tenantID, companyID, productID)
	ctx = tenant.WithScope(db.ContextWithTx(ctx, tx), tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{DB: pool})).(*DefaultService)
	result, err := svc.ValidateBarcodes(ctx, types.BarcodeValidationRequest{Codes: []string{"ALT-ONE", "UPC-ONE", "PACK-ONE", "PACK-MINT", "MINT-SKU"}})
	if err != nil || result.Valid || len(result.Duplicates) != 4 || result.Duplicates[3].VariantID != variantID {
		t.Fatalf("validation result = %+v, %v", result, err)
	}
	result, err = svc.ValidateBarcodes(ctx, types.BarcodeValidationRequest{Codes: []string{"ALT-ONE", "PACK-MINT"}, ExcludeProductID: productID})
	if err != nil || len(result.Duplicates) != 1 || result.Duplicates[0].VariantID != variantID {
		t.Fatalf("excluding only the product = %+v, %v", result, err)
	}
	for _, candidate := range []map[string]any{
		{"upc": "PACK-MINT"},
		{"packaging": map[string]any{"inner_packages": []any{map[string]any{"barcode": "UPC-ONE"}}}},
	} {
		if err := svc.requireUniqueBarcodes(ctx, "Product", "new", companyID, candidate); !apperr.IsConflict(err) {
			t.Fatalf("new product code collision accepted: %v", err)
		}
	}
}
