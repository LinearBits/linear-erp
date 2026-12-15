//go:build integration

package catalog

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The product reads other suites rely on, on Postgres: a live product of
// the company, the stored inventory account (deleted products included,
// inventory by default) and a caller's products by row scope.
func TestProductReadsPortOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co, other := uuid.NewString(), "co-"+uuid.NewString(), "co-"+uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Product Reads Tenant')`, tn)
	for _, c := range []string{co, other} {
		exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, $1, 'USD')`, c, tn)
	}
	wood, mug, gone, elsewhere := "wood-"+co, "mug-"+co, "gone-"+co, "else-"+co
	exec(`INSERT INTO products (id, tenant_id, company_id, name, inventory_account, created_by) VALUES
		($3, $1::uuid, $2, 'Wood', 'raw_materials_inventory', 'u1'), ($4, $1::uuid, $2, 'Mug', DEFAULT, 'u2'),
		($5, $1::uuid, $2, 'Gone', 'finished_goods_inventory', 'u1'), ($6, $1::uuid, $7, 'Elsewhere', 'raw_materials_inventory', 'u1')`,
		tn, co, wood, mug, gone, elsewhere, other)
	exec(`UPDATE products SET deleted_at = now() WHERE id = $1`, gone)

	port := NewProductReadsPort(pool)
	for _, c := range []struct {
		id   string
		want bool
	}{{wood, true}, {gone, false}, {elsewhere, false}, {"missing", false}} {
		if got, err := port.ProductInCompany(ctx, tn, co, c.id); err != nil || got != c.want {
			t.Fatalf("ProductInCompany(%s) = %v, %v; want %v", c.id, got, err, c.want)
		}
	}
	classes, err := port.ProductInventoryClasses(ctx, tn, co, []string{wood, mug, gone, elsewhere, "missing", wood})
	want := map[string]string{
		wood: plugincaps.RawMaterialsInventoryAccount, mug: plugincaps.InventoryAccount,
		gone: plugincaps.FinishedGoodsInventoryAccount, elsewhere: plugincaps.InventoryAccount, "missing": plugincaps.InventoryAccount,
	}
	if err != nil || !reflect.DeepEqual(classes, want) {
		t.Fatalf("classes = %v, %v; want %v", classes, err, want)
	}
	ids, err := port.ProductIDsInScope(ctx, tn, co, plugincaps.RowScope{"created_by": "u1"})
	if err != nil || !reflect.DeepEqual(ids, []string{wood}) {
		t.Fatalf("u1's live products = %v, %v; want only %s", ids, err, wood)
	}
	all, err := port.ProductIDsInScope(ctx, tn, co, nil)
	sort.Strings(all)
	wantAll := []string{mug, wood}
	sort.Strings(wantAll)
	if err != nil || !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("company's live products = %v, %v; want %v", all, err, wantAll)
	}
	if _, err := port.ProductIDsInScope(ctx, tn, co, plugincaps.RowScope{"1bad": "x"}); err == nil {
		t.Fatal("a scope SQL cannot express was accepted")
	}
}
