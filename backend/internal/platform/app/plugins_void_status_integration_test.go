//go:build integration

package app

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A generic void stores the status 'voided' (repository Void). An entity that
// is voidable while its table's status check refuses that value cannot be
// removed at all: Void fails on the check and Delete answers "must be voided".
// Such an entity is declared archive-only instead.
func TestVoidableEntitiesHaveAStatusCheckThatAcceptsVoided(t *testing.T) {
	testutil.RequireIntegrationDB(t)
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	if _, _, err := bootstrapPlugins(ctx, nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}
	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			if e.Table == "" || !entitypolicy.IsVoidable(e.Name) {
				continue
			}
			rows, err := pool.Query(ctx, `
				SELECT c.conname, pg_get_constraintdef(c.oid)
				FROM pg_constraint c
				WHERE c.conrelid = to_regclass('public.' || $1) AND c.contype = 'c'
				  AND pg_get_constraintdef(c.oid) LIKE '%(status = ANY (ARRAY[%'`, e.Table)
			if err != nil {
				t.Fatalf("%s: %v", e.Table, err)
			}
			for rows.Next() {
				var name, def string
				if err := rows.Scan(&name, &def); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(def, "'voided'") {
					t.Errorf("%s:%s is voidable but %s.%s refuses the status 'voided'", m.ID, e.Name, e.Table, name)
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
