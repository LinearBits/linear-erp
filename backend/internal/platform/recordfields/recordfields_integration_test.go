//go:build integration

package recordfields_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func useTypes(t *testing.T, defs ...entityregistry.EntityDefinition) {
	t.Helper()
	original := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	for _, def := range defs {
		registry.Register(def)
	}
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
}

// The fields come from the database itself, so a rule is offered what the
// table really has, and an id field leads to the table its foreign key names.
func TestFieldsOfARealTable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	useTypes(t,
		entityregistry.EntityDefinition{Name: "salesorder", TableName: "sales_orders", AllowedStatuses: []string{"draft", "confirmed"}},
		entityregistry.EntityDefinition{Name: "Customer", TableName: "customers"},
		entityregistry.EntityDefinition{Name: "NotThere", TableName: "no_such_table"},
	)
	fields, err := recordfields.NewReader(pool).Fields(ctx, "SalesOrder")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]recordfields.Kind{
		"id": recordfields.Text, "status": recordfields.Text, "customer_id": recordfields.Record, "created_at": recordfields.DateTime,
	} {
		if field, ok := recordfields.Find(fields, name); !ok || field.Kind != want {
			t.Errorf("%s is %+v (%v), want %s", name, field, ok, want)
		}
	}
	if customer, _ := recordfields.Find(fields, "customer_id"); customer.Record != "Customer" {
		t.Errorf("customer_id leads to a %q", customer.Record)
	}
	for _, hidden := range []string{"tenant_id", "company_id"} {
		if _, ok := recordfields.Find(fields, hidden); ok {
			t.Errorf("a rule is offered %s", hidden)
		}
	}
	if fields, err := recordfields.NewReader(pool).Fields(ctx, "NotThere"); err != nil || len(fields) != 0 {
		t.Errorf("a table that is not there: %v, %v", fields, err)
	}
}

// A write holds the only connection it will get while the pool is busy. The
// fields it needs to put a rule to it are read on that connection.
func TestFieldsAreReadOnTheConnectionOfTheTransaction(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	config := testutil.OpenIntegrationPool(t, ctx).Config()
	config.MaxConns, config.MinConns = 1, 0
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	useTypes(t, entityregistry.EntityDefinition{Name: "Customer", TableName: "customers"})
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	short, stop := context.WithTimeout(db.ContextWithTx(ctx, tx), 5*time.Second)
	defer stop()
	if fields, err := recordfields.NewReader(pool).Fields(short, "Customer"); err != nil || len(fields) == 0 {
		t.Fatalf("with the pool's only connection in use: %d fields, %v", len(fields), err)
	}
}
