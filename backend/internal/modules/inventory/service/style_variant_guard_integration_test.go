//go:build integration

package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A clothes style with sizes/colours is stocked per variant: a sale, receipt
// or adjustment that names the style without a variant is refused, a variant
// line or a plain product passes, and reversals of earlier documents pass.
func TestRequireVariantForStyles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Guard Tenant", "Guard Shop")
	t.Cleanup(func() {
		for _, table := range []string{"product_variants", "products"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	shirt, soap, retiredStyle := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, p := range []struct{ id, name string }{{shirt, "Shirt"}, {soap, "Soap"}, {retiredStyle, "Old tee"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`, p.id, tenantID, companyID, p.name); err != nil {
			t.Fatal(err)
		}
	}
	variant := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, is_active) VALUES
		($1, $2, $3, $4, 'M / Blue', 'SHIRT-M-BLUE', true),
		($5, $2, $3, $6, 'L / Grey', 'TEE-L-GREY', false)`, variant, tenantID, companyID, shirt, uuid.NewString(), retiredStyle); err != nil {
		t.Fatal(err)
	}

	check := func(cmds ...stockMutationCommand) error {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		// Catalog answers in the stock transaction (catalog.stock_facts).
		catalog := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
			return stockfacts.New(pool), true, nil
		}
		return requireVariantForStyles(db.ContextWithTx(ctx, tx), catalog, tenantID, cmds)
	}

	err := check(stockMutationCommand{ProductID: shirt, MovementType: "adjustment", Delta: 5})
	if err == nil || !strings.Contains(err.Error(), "Shirt has variants") {
		t.Fatalf("style without variant: err = %v", err)
	}
	if err := check(stockMutationCommand{ProductID: shirt, VariantID: variant, MovementType: "sale", Delta: -1}); err != nil {
		t.Fatalf("variant line: %v", err)
	}
	if err := check(stockMutationCommand{ProductID: soap, MovementType: "receive", Delta: 10}); err != nil {
		t.Fatalf("plain product: %v", err)
	}
	if err := check(stockMutationCommand{ProductID: retiredStyle, MovementType: "adjustment", Delta: 1}); err != nil {
		t.Fatalf("only inactive variants: %v", err)
	}
	if err := check(stockMutationCommand{ProductID: shirt, MovementType: "return_restock", Delta: 1}); err != nil {
		t.Fatalf("reversal of an earlier sale: %v", err)
	}

	// Catalog answers inside the stock transaction: a variant the transaction
	// itself added, not yet committed, already makes soap a style.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, is_active)
		VALUES ($1, $2, $3, $4, 'Lavender', 'SOAP-LAV', true)`, uuid.NewString(), tenantID, companyID, soap); err != nil {
		t.Fatal(err)
	}
	catalog := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
		return stockfacts.New(pool), true, nil
	}
	err = requireVariantForStyles(db.ContextWithTx(ctx, tx), catalog, tenantID,
		[]stockMutationCommand{{ProductID: soap, MovementType: "receive", Delta: 1}})
	if err == nil || !strings.Contains(err.Error(), "Soap has variants") {
		t.Fatalf("variant added in the same transaction: err = %v", err)
	}
}
