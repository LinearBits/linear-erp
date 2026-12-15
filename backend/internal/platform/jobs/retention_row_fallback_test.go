package jobs

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// One soft-deleted row that another table still references used to fail the
// whole table's purge every night. It now keeps only itself.
func TestPurgeOldSoftDeletes_OneReferencedRowDoesNotBlockTheTable_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	db := testutil.OpenIntegrationPool(t, ctx)
	purgeAnyTable(t)

	drop := func() {
		c, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, _ = db.Exec(c, `DROP TABLE IF EXISTS zz_retention_child; DROP TABLE IF EXISTS zz_retention_parent`)
	}
	drop()
	t.Cleanup(drop)
	if _, err := db.Exec(ctx, `
		CREATE TABLE zz_retention_parent (id text PRIMARY KEY, deleted_at timestamptz);
		CREATE TABLE zz_retention_child (id text PRIMARY KEY, parent_id text NOT NULL REFERENCES zz_retention_parent(id));
		INSERT INTO zz_retention_parent VALUES
			('old-free-1', now() - interval '200 days'),
			('old-free-2', now() - interval '120 days'),
			('old-referenced', now() - interval '300 days'),
			('recent', now() - interval '5 days'),
			('live', NULL);
		INSERT INTO zz_retention_child VALUES ('c1', 'old-referenced');`); err != nil {
		t.Fatalf("fixture: %v", err)
	}

	if err := purgeOldSoftDeletes(ctx, db, 90, slog.Default()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	var left []string
	rows, err := db.Query(ctx, `SELECT id FROM zz_retention_parent ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		left = append(left, id)
	}
	rows.Close()
	want := []string{"live", "old-referenced", "recent"}
	if len(left) != len(want) {
		t.Fatalf("rows left = %v, want %v (the unreferenced old rows must be purged)", left, want)
	}
	for i := range want {
		if left[i] != want[i] {
			t.Fatalf("rows left = %v, want %v", left, want)
		}
	}

	deleted, deferred, err := purgeSoftDeletedRowByRow(ctx, db, "zz_retention_parent", time.Now().AddDate(0, 0, -90))
	if err != nil || deleted != 0 || deferred != 1 {
		t.Fatalf("second pass: deleted=%d deferred=%d err=%v, want 0/1", deleted, deferred, err)
	}
}
