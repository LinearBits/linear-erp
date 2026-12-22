//go:build integration

package app

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The audit log screen reads entries moved to the archive with the rest, each
// workspace its own.
func TestArchivedAuditEntriesStayReadableByTheirWorkspaceOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	// The plugins declare the entities, AuditLog among them.
	if _, _, err := bootstrapPlugins(ctx, nil); err != nil {
		t.Fatal(err)
	}
	mine, other := uuid.NewString(), uuid.NewString()
	recent, old, theirs := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, id := range []string{mine, other} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'audit history test')`, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx, `INSERT INTO audit_logs (id, tenant_id, action, entity_type, created_at) VALUES
		($1, $4, 'update', 'Product', now() - interval '10 days'),
		($2, $4, 'delete', 'Product', now() - interval '800 days'),
		($3, $5, 'update', 'Product', now() - interval '800 days')`, recent, old, theirs, mine, other); err != nil {
		t.Fatal(err)
	}
	db := testutil.OpenIntegrationRLSDBPool(t, ctx)
	if _, err := db.Exec(tenant.BypassContext(ctx), `SELECT archive_audit_logs(365, 100000)`); err != nil {
		t.Fatal(err)
	}
	var archived int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM audit_logs_archive WHERE id = ANY($1)`, []string{recent, old, theirs}).Scan(&archived); err != nil || archived != 2 {
		t.Fatalf("%d entries archived, want 2 (%v)", archived, err)
	}

	repo := repository.NewPostgresEntityRepository(db)
	as := func(tenantID string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "u1", Role: "tenant_admin"})
	}
	read := func(tenantID string, filters map[string]any) []string {
		total, err := repo.Count(as(tenantID), "AuditLog", maps.Clone(filters))
		if err != nil {
			t.Fatal(err)
		}
		rows, _, err := repo.List(as(tenantID), "AuditLog", filters, 50, 0)
		if err != nil {
			t.Fatal(err)
		}
		if int(total) != len(rows) {
			t.Errorf("counted %d, listed %d", total, len(rows))
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row["id"].(string))
		}
		return ids
	}
	if got := read(mine, map[string]any{}); len(got) != 2 || !slices.Contains(got, recent) || !slices.Contains(got, old) {
		t.Errorf("the workspace reads %v, want its two entries", got)
	}
	if got := read(mine, map[string]any{"action": "delete"}); !slices.Equal(got, []string{old}) {
		t.Errorf("deletions: %v, want the archived one", got)
	}
	if got := read(other, map[string]any{}); !slices.Equal(got, []string{theirs}) {
		t.Errorf("the other workspace reads %v, want its own entry", got)
	}
	page, err := repo.QueryEntityPage(as(mine), "AuditLog", plugincaps.QueryPageParams{Sort: "-created_at", Limit: 1, Offset: 1})
	if err != nil || len(page.Items) != 1 || page.Items[0]["id"] != old {
		t.Errorf("the second page, newest first: %+v, %v", page, err)
	}
	if row, err := repo.Get(as(mine), "AuditLog", old); err != nil || row["action"] != "delete" {
		t.Errorf("opening the archived entry: %v, %v", row, err)
	}
	if _, err := repo.Get(as(other), "AuditLog", old); err == nil {
		t.Error("another workspace opened the archived entry")
	}
	if _, err := repo.Create(as(mine), "AuditLog", map[string]any{"id": uuid.NewString(), "action": "note", "tenant_id": mine}); err != nil {
		t.Errorf("writing an entry: %v", err)
	}
	if got := read(mine, map[string]any{}); len(got) != 3 {
		t.Errorf("after a new entry the workspace reads %v", got)
	}
}
