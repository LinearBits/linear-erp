//go:build integration

package refguard_test

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestUsed(t *testing.T) {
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
		INSERT INTO public.uses_parent VALUES ('t', 'used'), ('t', 'free'), ('t', 'archived'), ('t', 'moved'), ('t', 'welcomed');
		INSERT INTO public.uses_child VALUES ('t', 'used', now()), ('t', 'free', now() - interval '1 day'), ('t', 'moved', now() - interval '3 days');
		CREATE TABLE public.uses_extra (parent_id text REFERENCES public.uses_parent (id), kind text, created_at timestamptz);
		INSERT INTO public.uses_extra VALUES ('welcomed', 'made along', now()), ('used', NULL, now());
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
	if len(uses) != 3 {
		t.Fatalf("the parts of a record are not uses of it: %+v", uses)
	}
	refguard.LeaveOut(uses, "uses_extra", "kind = 'made along'")
	from, to := time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour)
	for id, want := range map[string]string{"used": "uses_child", "archived": "uses_archived", "moved": "uses_child", "free": "", "welcomed": ""} {
		if got, err := refguard.Used(ctx, tx, uses, id, from, to); err != nil || got != want {
			t.Errorf("%s is used in %q (%v), want %q", id, got, err, want)
		}
	}
	if got, err := refguard.Used(ctx, tx, nil, "free", from, to); err != nil || got != "" {
		t.Errorf("nothing points at such a table: %q %v", got, err)
	}
}
