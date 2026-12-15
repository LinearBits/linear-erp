//go:build integration

package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// txPool runs the lookup's query in the test's transaction.
type txPool struct {
	db.Pool
	tx pgx.Tx
}

func (p txPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.tx.Query(ctx, sql, args...)
}

func TestScanCodeLookupSkipsWhatTheTillCannotSell(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	tenantID, companyID := uuid.NewString(), "scan-"+uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Scan Test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Scan Test', 'USD')`, companyID, tenantID)
	product := func(id, sku, upc string, active, archived, inPOS bool) {
		exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, upc, is_active, archived, available_in_pos)
			VALUES ($1, $2::uuid, $3, $1, NULLIF($4, ''), NULLIF($5, ''), $6, $7, $8)`,
			id+companyID, tenantID, companyID, sku, upc, active, archived, inPOS)
	}
	product("live", "LIVE-SKU", "UPC-LIVE", true, false, true)
	product("archived", "OLD-SKU", "UPC-OLD", true, true, true)
	product("inactive", "OFF-SKU", "", false, false, true)
	product("backroom", "BACK-SKU", "", true, false, false)
	product("dup", "UPC-OLD", "", true, false, true)
	exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, is_active, archived) VALUES
		($1, $2::uuid, $3, $4, 'Live variant', 'V-LIVE', true, false),
		($5, $2::uuid, $3, $4, 'Retired variant', 'V-OLD', true, true),
		($6, $2::uuid, $3, $7, 'Variant of archived', 'V-ARCH', true, false)`,
		"vlive"+companyID, tenantID, companyID, "live"+companyID, "vold"+companyID, "varch"+companyID, "archived"+companyID)

	scans := postgresScanCodes{pool: txPool{tx: tx}}
	cases := []struct {
		code, product, variant string
	}{
		{"LIVE-SKU", "live", ""},
		{"UPC-LIVE", "live", ""},
		{"OLD-SKU", "", ""},
		{"OFF-SKU", "", ""},
		{"BACK-SKU", "", ""},
		{"UPC-OLD", "dup", ""},
		{"V-LIVE", "", "vlive"},
		{"V-OLD", "", ""},
		{"V-ARCH", "", ""},
	}
	for _, tc := range cases {
		hit, err := scans.LookupScanCode(ctx, tenantID, companyID, tc.code)
		if err != nil {
			t.Fatalf("%s: %v", tc.code, err)
		}
		gotProduct, gotVariant := "", ""
		if hit.Product != nil {
			gotProduct = hit.Product["id"].(string)
		}
		if hit.Variant != nil {
			gotVariant = hit.Variant["id"].(string)
		}
		wantProduct, wantVariant := "", ""
		if tc.product != "" {
			wantProduct = tc.product + companyID
		}
		if tc.variant != "" {
			wantVariant = tc.variant + companyID
		}
		if gotProduct != wantProduct || gotVariant != wantVariant {
			t.Fatalf("%s matched product %q variant %q, want %q %q", tc.code, gotProduct, gotVariant, wantProduct, wantVariant)
		}
	}
}
