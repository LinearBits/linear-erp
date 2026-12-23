//go:build integration

package refguard_test

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestUsedSince(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		SET LOCAL search_path TO public;
		CREATE TABLE public.uses_parent (tenant_id text, id text PRIMARY KEY, UNIQUE (tenant_id, id));
		CREATE TABLE public.uses_child (tenant_id text, parent_id text, created_at timestamptz, FOREIGN KEY (tenant_id, parent_id) REFERENCES public.uses_parent (tenant_id, id));
		CREATE TABLE public.uses_part (parent_id text REFERENCES public.uses_parent (id));
		CREATE TABLE public.uses_archived (parent_ref text, created_at timestamptz);
		INSERT INTO public.uses_parent VALUES ('t', 'used'), ('t', 'free'), ('t', 'archived');
		INSERT INTO public.uses_child VALUES ('t', 'used', now()), ('t', 'free', now() - interval '1 day');
		INSERT INTO public.uses_part VALUES ('free');
		INSERT INTO public.uses_archived VALUES ('archived', now());
		INSERT INTO public.suite_fk_archive (table_name, constraint_name, ref_table, definition)
		VALUES ('uses_archived', 'uses_archived_fkey', 'uses_parent', 'FOREIGN KEY (parent_ref) REFERENCES uses_parent(id)');`); err != nil {
		t.Fatal(err)
	}
	guard := &refguard.Guard{TTL: time.Hour}
	guard.Bind(tx)
	uses, err := guard.Uses(ctx, tx, "uses_parent")
	if err != nil {
		t.Fatal(err)
	}
	if len(uses) != 2 {
		t.Fatalf("the parts of a record are not uses of it: %+v", uses)
	}
	for id, want := range map[string]string{"used": "uses_child", "archived": "uses_archived", "free": ""} {
		if got, err := refguard.UsedSince(ctx, tx, uses, id, time.Now().Add(-time.Hour)); err != nil || got != want {
			t.Errorf("%s is used in %q (%v), want %q", id, got, err, want)
		}
	}
	if got, err := refguard.UsedSince(ctx, tx, nil, "free", time.Now()); err != nil || got != "" {
		t.Errorf("nothing points at such a table: %q %v", got, err)
	}
}
