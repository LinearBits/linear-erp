//go:build integration

package repository_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Reads and writes sent together do what the same calls do one by one.
func TestEntityBatchMatchesSingleCalls(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	bypass := tenant.BypassContext(ctx)
	tenantID, companyID, otherCompanyID := uuid.NewString(), "co-"+uuid.NewString(), "co-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Batch tenant", "Batch company")
	product, warehouse, level := "p-"+uuid.NewString(), "w-"+uuid.NewString(), "s-"+uuid.NewString()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO products (id, tenant_id, company_id, name, sku, price) VALUES ($1, $2::uuid, $3, 'Batch product', $1, 1)`, []any{product, tenantID, companyID}},
		{`INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2::uuid, $3, 'Batch warehouse', 'WH-BT', true)`, []any{warehouse, tenantID, companyID}},
		{`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available) VALUES ($1, $2::uuid, $3, $4, $5, 10, 10)`,
			[]any{level, tenantID, companyID, product, warehouse}},
	} {
		if _, err := pool.Exec(bypass, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"stock_movements", "stock_levels", "products", "warehouses"} {
			_, _ = pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM `+table+` WHERE tenant_id = $1::uuid`, tenantID)
		}
	})

	entities := entityregistry.NewRegistry()
	original := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
	for name, table := range map[string]string{"Product": "products", "StockLevel": "stock_levels", "StockMovement": "stock_movements"} {
		entities.Register(entityregistry.EntityDefinition{Name: name, TableName: table})
	}
	repo := entityrepo.NewPostgresEntityRepository(pool)
	txs := postgres.NewTxManager(pool)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1"})
	elsewhere := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: otherCompanyID, UserID: "u1"})
	inTx := func(ctx context.Context, fn func(context.Context) error) error {
		return txs.WithTx(ctx, func(ctx context.Context, _ db.Tx) error { return fn(ctx) })
	}
	movement := func(id string) plugincaps.EntityWrite {
		return plugincaps.EntityWrite{Entity: "StockMovement", Payload: map[string]any{
			"id": id, "tenant_id": tenantID, "company_id": companyID, "product_id": product, "warehouse_id": warehouse,
			"movement_type": "sale", "quantity": -1,
		}}
	}
	onHand := func(quantity float64) plugincaps.EntityWrite {
		return plugincaps.EntityWrite{Entity: "StockLevel", ID: level, Payload: map[string]any{"quantity_on_hand": quantity}}
	}

	reads := func() []plugincaps.EntityRead {
		byProduct := func() map[string]any { return map[string]any{"product_id": product} }
		return []plugincaps.EntityRead{
			{Entity: "Product", ID: product},
			{Entity: "Product", ID: "missing"},
			{Entity: "StockLevel", Filters: byProduct(), Limit: 1, Lock: true},
			{Entity: "StockLevel", Filters: byProduct(), Limit: 5},
			{Entity: "StockLevel", Filters: map[string]any{"product_id": "missing"}, Limit: 5},
			{Entity: "StockLevel", Filters: byProduct(), Sum: "quantity_on_hand"},
		}
	}
	for name, ctx := range map[string]context.Context{"own company": scoped, "another company": elsewhere} {
		if err := inTx(ctx, func(ctx context.Context) error {
			together, err := repo.ReadEach(ctx, reads())
			if err != nil {
				return err
			}
			single, err := plugincaps.ReadOneByOne(ctx, repo, reads())
			if err != nil {
				return err
			}
			for i := range reads() {
				if len(together[i].Rows) != len(single[i].Rows) || together[i].Sum != single[i].Sum ||
					!reflect.DeepEqual(together[i].Row(), single[i].Row()) {
					t.Errorf("%s: read %d together = %+v, alone = %+v", name, i, together[i], single[i])
				}
			}
			if own := name == "own company"; own != (together[0].Row() != nil) || own != (together[5].Sum == 10) {
				t.Errorf("%s: product %v, on hand %v", name, together[0].Row(), together[5].Sum)
			}
			return nil
		}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	// Writes are made in order: the last update of a row stands.
	first := "m-" + uuid.NewString()
	if err := inTx(scoped, func(ctx context.Context) error {
		n, err := repo.WriteEach(ctx, []plugincaps.EntityWrite{onHand(9), movement(first), onHand(8)})
		if err == nil && n != 3 {
			t.Errorf("WriteEach made %d writes, want 3", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	stored := func() (quantity float64, movements int) {
		t.Helper()
		if err := pool.QueryRow(bypass, `SELECT quantity_on_hand::float8, (SELECT count(*) FROM stock_movements WHERE tenant_id = $2::uuid) FROM stock_levels WHERE id = $1`,
			level, tenantID).Scan(&quantity, &movements); err != nil {
			t.Fatal(err)
		}
		return quantity, movements
	}
	if quantity, movements := stored(); quantity != 8 || movements != 1 {
		t.Fatalf("after the batch: on hand %v, movements %d", quantity, movements)
	}

	// A refused write names itself, and the transaction undoes the others.
	missing := plugincaps.EntityWrite{Entity: "StockLevel", ID: "missing", Payload: map[string]any{"quantity_on_hand": 1}}
	for _, c := range []struct {
		name   string
		writes []plugincaps.EntityWrite
		failed int
		is     func(error) bool
	}{
		{"duplicate movement", []plugincaps.EntityWrite{onHand(7), movement("m-" + uuid.NewString()), movement(first), onHand(6)}, 2, func(err error) bool {
			var pgErr *pgconn.PgError
			return errors.As(err, &pgErr) && pgErr.Code == "23505"
		}},
		{"missing row", []plugincaps.EntityWrite{onHand(7), missing, onHand(6)}, 1, apperr.IsNotFound},
	} {
		var failed int
		err := inTx(scoped, func(ctx context.Context) (err error) {
			failed, err = repo.WriteEach(ctx, c.writes)
			return err
		})
		if !c.is(err) || failed != c.failed {
			t.Errorf("%s: write %d failed with %v, want write %d", c.name, failed, err, c.failed)
		}
		if quantity, movements := stored(); quantity != 8 || movements != 1 {
			t.Errorf("%s: on hand %v, movements %d were kept", c.name, quantity, movements)
		}
	}
}
