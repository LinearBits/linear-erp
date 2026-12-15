package jobs

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// With cross-suite keys decoupled the database no longer refuses deleting a
// row another suite points at: the purge applies the archived keys through
// refguard, keeping a referenced row (NO ACTION) and clearing a SET NULL one.
func TestPurgeOldSoftDeletes_AppliesDecoupledKeys_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	db := testutil.OpenIntegrationPool(t, ctx)

	prev := softDeletePurgeable
	softDeletePurgeable = func(table string) (bool, error) { return strings.HasPrefix(table, "zz_guard_"), nil }
	cleanup := func() {
		c, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, _ = db.Exec(c, `DELETE FROM public.suite_fk_archive WHERE table_name LIKE 'zz_guard_%';
			DROP TABLE IF EXISTS zz_guard_child; DROP TABLE IF EXISTS zz_guard_note; DROP TABLE IF EXISTS zz_guard_parent`)
	}
	cleanup()
	t.Cleanup(func() {
		softDeletePurgeable = prev
		cleanup()
		refguard.Default().Bind(nil)
	})
	if _, err := db.Exec(ctx, `
		CREATE TABLE zz_guard_parent (id text PRIMARY KEY, deleted_at timestamptz);
		CREATE TABLE zz_guard_child (id text PRIMARY KEY, parent_id text NOT NULL);
		CREATE TABLE zz_guard_note (id text PRIMARY KEY, parent_id text);
		INSERT INTO zz_guard_parent VALUES
			('old-free', now() - interval '200 days'),
			('old-referenced', now() - interval '300 days'),
			('old-noted', now() - interval '150 days'),
			('recent', now() - interval '5 days'),
			('live', NULL);
		INSERT INTO zz_guard_child VALUES ('c1', 'old-referenced');
		INSERT INTO zz_guard_note VALUES ('n1', 'old-noted');
		INSERT INTO public.suite_fk_archive (table_name, constraint_name, ref_table, definition) VALUES
			('zz_guard_child', 'zz_guard_child_parent_id_fkey', 'zz_guard_parent', 'FOREIGN KEY (parent_id) REFERENCES zz_guard_parent(id)'),
			('zz_guard_note', 'zz_guard_note_parent_id_fkey', 'zz_guard_parent', 'FOREIGN KEY (parent_id) REFERENCES zz_guard_parent(id) ON DELETE SET NULL');`); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	refguard.Default().Bind(db)

	if err := purgeOldSoftDeletes(ctx, db, 90, slog.Default()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	var left string
	if err := db.QueryRow(ctx, `SELECT string_agg(id, ',' ORDER BY id) FROM zz_guard_parent`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "live,old-referenced,recent" {
		t.Fatalf("parents left = %s, want live,old-referenced,recent", left)
	}
	var noteParent *string
	if err := db.QueryRow(ctx, `SELECT parent_id FROM zz_guard_note WHERE id = 'n1'`).Scan(&noteParent); err != nil {
		t.Fatal(err)
	}
	if noteParent != nil {
		t.Fatalf("SET NULL key left parent_id = %q", *noteParent)
	}
}
