//go:build integration

package workspacedata_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/customermerge"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/suiteownership"
)

// With a row of a customer in every table that can hold one, joining that
// customer to another leaves nothing that names them but what is declared to
// stay. A new table that names a customer fails here until its module declares it.
func TestCustomerRecords_MoveFromEveryTable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db := newFilledDatabase(t, ctx)
	owners, err := suiteownership.Build(pluginkit.All())
	require.NoError(t, err)
	stays := map[string]string{"customers": "the card itself"}
	shop := db.addWorkspace(t, ctx, "joined-customers")
	keep, joined := rowID(db, shop, "customers", 0), rowID(db, shop, "customers", 1)
	run := func(sql string, args ...any) {
		_, err := db.Exec(ctx, sql, args...)
		require.NoError(t, err, sql)
	}
	last := func(table, set string, args ...any) {
		name := pgx.Identifier{table}.Sanitize()
		run(fmt.Sprintf(`UPDATE %s SET %s WHERE tenant_id = $1 AND ctid = (SELECT max(ctid) FROM %s WHERE tenant_id = $1)`, name, set, name), append([]any{shop}, args...)...)
	}
	run(`DO $$ DECLARE k record; BEGIN
		FOR k IN SELECT conrelid::regclass AS t, conname FROM pg_constraint c JOIN pg_class r ON r.oid = c.conrelid
		          WHERE contype = 'f' AND r.relnamespace IN (SELECT oid FROM pg_namespace WHERE nspname !~ '^(pg_|information)')
		LOOP EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', k.t, k.conname); END LOOP;
	END $$`)
	for _, table := range db.tables {
		run(`ALTER TABLE ` + pgx.Identifier{table}.Sanitize() + ` DISABLE TRIGGER USER`)
		for _, col := range db.columns[table] {
			if col.name == "customer_id" && col.settable && col.kind == "text" {
				last(table, `customer_id = $2`, joined)
			}
		}
	}
	for _, manifest := range pluginkit.All() {
		for _, c := range manifest.CustomerRecords {
			owner, _ := owners.Suite(c.Table)
			for _, e := range manifest.Entities {
				own, _ := owners.Suite(e.Table)
				require.Equal(t, own, owner, "module %s declares %s, which another suite owns", manifest.ID, c.Table)
			}
			switch {
			case c.Stays != "":
				stays[c.Table] = c.Stays
			case c.Type != "":
				last(c.Table, fmt.Sprintf(`%s = 'Customer', %s = $2`, c.Type, c.ColumnName()), joined)
			}
		}
	}
	last("parked_orders", `customer = jsonb_build_object('id', $2::text, 'name', 'Ana')`, joined)

	run(`UPDATE users SET customer_id = NULL WHERE tenant_id = $1 AND customer_id = $2`, shop, keep)

	// named lists the tables with a row that names the customer in any column.
	named := func(id string) []string {
		var out []string
		for _, table := range db.tables {
			var found bool
			require.NoError(t, db.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s x WHERE tenant_id = $1 AND to_jsonb(x)::text LIKE '%%' || $2 || '%%')`,
				pgx.Identifier{table}.Sanitize()), shop, id).Scan(&found), table)
			if found {
				out = append(out, table)
			}
		}
		slices.Sort(out)
		return out
	}
	before := named(joined)
	require.Greater(t, len(before), 35, "%v", before)

	pair := customermerge.Pair{TenantID: shop, Keep: keep, Joined: joined}
	found, err := customermerge.Any(ctx, db, pair)
	require.NoError(t, err)
	require.True(t, found)
	records, err := customermerge.Count(ctx, db, pair)
	require.NoError(t, err)
	require.Greater(t, len(records), 20)
	tx, err := db.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	require.NoError(t, customermerge.Move(ctx, tx, pair))
	require.NoError(t, tx.Commit(ctx))

	found, err = customermerge.Any(ctx, db, pair)
	require.NoError(t, err)
	require.False(t, found)
	kept := named(keep)
	for _, table := range before {
		if stays[table] == "" {
			require.Contains(t, kept, table)
		}
	}
	for _, table := range named(joined) {
		require.NotEmpty(t, stays[table], "%s still names the customer that was joined to another: declare it in its module's customer_records.go", table)
	}
}
