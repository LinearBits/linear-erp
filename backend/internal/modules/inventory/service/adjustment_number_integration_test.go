//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A number typed by hand that the series later reaches is skipped: taking it
// would fail the unique index and roll the series back with every create.
func TestNextStockAdjustmentNumberSkipsATypedNumber(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Adjustment Number Tenant", "Shop A")
	t.Cleanup(func() {
		for _, table := range []string{"stock_adjustments", "products", "document_sequences"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	productID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, sku) VALUES ($1, $2, $3, 'Soap', 'SOAP')`,
		productID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_adjustments (id, tenant_id, company_id, product_id, adjustment_number, adjustment_type)
		VALUES ($1, $2, $3, $4, 'ADJ-000001', 'add')`, uuid.NewString(), tenantID, companyID, productID); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ADJ-000002", "ADJ-000003"} {
		var got string
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			var err error
			got, err = nextStockAdjustmentNumber(db.ContextWithTx(ctx, tx), nil, tenantID, companyID)
			return err
		})
		if err != nil || got != want {
			t.Fatalf("number = %q (%v), want %q", got, err, want)
		}
	}
}
