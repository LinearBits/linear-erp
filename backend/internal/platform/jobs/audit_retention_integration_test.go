//go:build integration

package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type auditFixture struct {
	t     *testing.T
	ctx   context.Context
	admin *pgxpool.Pool
}

func newAuditFixture(t *testing.T) auditFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return auditFixture{t: t, ctx: ctx, admin: testutil.OpenIntegrationPool(t, ctx)}
}

// workspace adds a tenant that keeps its audit log days days (0: the standard).
func (f auditFixture) workspace(days int) string {
	f.t.Helper()
	id := uuid.NewString()
	if _, err := f.admin.Exec(f.ctx, `INSERT INTO tenants (id, name, audit_retention_days) VALUES ($1, 'audit retention test', NULLIF($2, 0))`, id, days); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f auditFixture) entry(tenantID string, ageDays int) string {
	f.t.Helper()
	id := uuid.NewString()
	if _, err := f.admin.Exec(f.ctx, `INSERT INTO audit_logs (id, tenant_id, action, entity_type, entity_id, user_email, actor_email, resource, before_json, after_json, created_at)
		VALUES ($1, $2, 'update', 'Product', 'p1', 'a@example.test', 'a@example.test', 'orbit_comments',
			'{"profileId":"p","authorName":"Ann","body":"hi"}', '{"comment":{"profileId":"p","body":"hi"},"reason":"spam"}',
			now() - make_interval(days => $3))`, id, tenantID, ageDays); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f auditFixture) where(id string) string {
	f.t.Helper()
	var live, archived bool
	if err := f.admin.QueryRow(f.ctx, `SELECT EXISTS (SELECT 1 FROM audit_logs WHERE id = $1), EXISTS (SELECT 1 FROM audit_logs_archive WHERE id = $1)`, id).Scan(&live, &archived); err != nil {
		f.t.Fatal(err)
	}
	switch {
	case live && archived:
		return "both"
	case live:
		return "live"
	case archived:
		return "archive"
	}
	return "gone"
}

// The server's own roles can add to the audit log and nothing else, except that
// erasing an account blanks what identifies the person.
func TestTheServerCannotRewriteTheAuditLog(t *testing.T) {
	f := newAuditFixture(t)
	db := testutil.OpenIntegrationRLSDBPool(t, f.ctx)
	workspace := f.workspace(0)
	live, archived := f.entry(workspace, 1), f.entry(workspace, 500)
	if err := runArchivalPass(tenant.BypassContext(f.ctx), db, ArchivalConfig{Enabled: true, RetentionDays: 365, Tables: []string{"audit_logs"}}); err != nil {
		t.Fatal(err)
	}
	if f.where(live) != "live" || f.where(archived) != "archive" {
		t.Fatalf("live entry is in %s, old entry in %s", f.where(live), f.where(archived))
	}

	contexts := map[string]context.Context{
		"workspace role": tenant.WithScope(f.ctx, tenant.Scope{TenantID: workspace, UserID: "u1", Role: "tenant_admin"}),
		"bypass role":    tenant.BypassContext(f.ctx),
	}
	for role, ctx := range contexts {
		for table, id := range map[string]string{"audit_logs": live, "audit_logs_archive": archived} {
			for name, change := range map[string]string{
				"delete":                  `DELETE FROM ` + table + ` WHERE id = $1`,
				"action":                  `UPDATE ` + table + ` SET action = 'create' WHERE id = $1`,
				"age":                     `UPDATE ` + table + ` SET created_at = now() - interval '9 years' WHERE id = $1`,
				"soft delete":             `UPDATE ` + table + ` SET deleted_at = now() WHERE id = $1`,
				"somebody else's name":    `UPDATE ` + table + ` SET actor_email = 'b@example.test' WHERE id = $1`,
				"copied record rewritten": `UPDATE ` + table + ` SET before_json = '{"body":"bye"}' WHERE id = $1`,
				"copied record dropped":   `UPDATE ` + table + ` SET before_json = NULL WHERE id = $1`,
			} {
				_, err := db.Exec(ctx, change, id)
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
					t.Errorf("%s, %s on %s: %v, want it refused", role, name, table, err)
				}
			}
			for name, change := range map[string]string{
				"clear the person": `UPDATE ` + table + ` SET actor_email = NULL, user_email = NULL, user_name = NULL, ip_address = NULL, user_agent = NULL WHERE id = $1`,
				"clear the words":  `UPDATE ` + table + ` SET before_json = before_json - '{authorName,body}'::text[] WHERE id = $1`,
			} {
				if tag, err := db.Exec(ctx, change, id); err != nil || tag.RowsAffected() != 1 {
					t.Errorf("%s, %s on %s: %v rows, %v", role, name, table, tag.RowsAffected(), err)
				}
			}
		}
	}
	// Only a moderated comment's copy may lose words: any other record's before
	// and after are the evidence.
	product := uuid.NewString()
	if _, err := f.admin.Exec(f.ctx, `INSERT INTO audit_logs (id, tenant_id, action, resource, before_json) VALUES ($1, $2, 'update', 'products', '{"price":1,"body":"x"}')`, product, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(contexts["bypass role"], `UPDATE audit_logs SET before_json = before_json - 'body' WHERE id = $1`, product); err == nil {
		t.Error("a product's recorded values were cut")
	}
}

func TestAuditEntriesAreKeptForTheirWorkspacesPeriod(t *testing.T) {
	f := newAuditFixture(t)
	db := testutil.OpenIntegrationRLSDBPool(t, f.ctx)
	bypass := tenant.BypassContext(f.ctx)
	standard, short, long := f.workspace(0), f.workspace(400), f.workspace(5000)

	type kept struct {
		id   string
		want string
		what string
	}
	entries := []kept{
		{f.entry(standard, 2000), "archive", "standard period, five years old"},
		{f.entry(standard, 3000), "gone", "standard period, eight years old"},
		{f.entry(short, 380), "archive", "400 day period, 380 days old"},
		{f.entry(short, 420), "gone", "400 day period, 420 days old"},
		{f.entry(long, 3000), "archive", "5000 day period, 3000 days old"},
		{f.entry(long, 5100), "gone", "5000 day period, 5100 days old"},
		{f.entry(standard, 300), "live", "standard period, 300 days old"},
	}
	if err := runArchivalPass(bypass, db, ArchivalConfig{Enabled: true, RetentionDays: 365, Tables: []string{"audit_logs"}}); err != nil {
		t.Fatal(err)
	}
	// Two more that never were archived: the live table follows the same rule.
	entries = append(
		entries,
		kept{f.entry(short, 421), "gone", "400 day period, 421 days old, never archived"},
		kept{f.entry(standard, 2001), "live", "standard period, 2001 days old, never archived"},
	)
	if err := purgeOldAuditLogs(bypass, db, audit.DefaultRetentionDays); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if got := f.where(e.id); got != e.want {
			t.Errorf("%s: %s, want %s", e.what, got, e.want)
		}
	}

	// A server set to a week, and a direct call of the old function, still keep
	// a year.
	young := f.entry(standard, 360)
	if err := purgeOldAuditLogs(bypass, db, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(bypass, `SELECT cleanup_old_audit_logs(1)`); err != nil {
		t.Fatal(err)
	}
	if got := f.where(young); got != "live" {
		t.Errorf("an entry of 360 days is %s", got)
	}
	if got := f.where(entries[4].id); got != "archive" {
		t.Errorf("a server period overruled the workspace's longer one: %s", got)
	}
	if _, err := f.admin.Exec(f.ctx, `UPDATE tenants SET audit_retention_days = 364 WHERE id = $1`, standard); err == nil {
		t.Error("a workspace was allowed to keep less than a year")
	}
}

func TestOldAuditCleanupFunctionKeepsSevenYears(t *testing.T) {
	f := newAuditFixture(t)
	workspace := f.workspace(0)
	inside, outside := f.entry(workspace, audit.DefaultRetentionDays-5), f.entry(workspace, audit.DefaultRetentionDays+5)
	if _, err := f.admin.Exec(f.ctx, `SELECT cleanup_old_audit_logs()`); err != nil {
		t.Fatal(err)
	}
	if f.where(inside) != "live" || f.where(outside) != "gone" {
		t.Errorf("just inside seven years: %s, just outside: %s", f.where(inside), f.where(outside))
	}
}

// The soft-delete purge walks every table with a deleted_at column, and the
// server's role cannot delete from this one.
func TestSoftDeletePurgeLeavesTheAuditLog(t *testing.T) {
	for _, table := range []string{"audit_logs", "audit_logs_archive"} {
		if ok, err := softDeletePurgeable(table); ok || err != nil {
			t.Errorf("%s: purgeable %v, %v", table, ok, err)
		}
	}
}

// The release before this one takes every relation with a deleted_at column for
// a table and deletes from it by ctid, so a view with one fails its nightly run
// while both releases share the database.
func TestOnlyTablesHaveDeletedAt(t *testing.T) {
	f := newAuditFixture(t)
	var views []string
	if err := f.admin.QueryRow(f.ctx, `SELECT COALESCE(array_agg(c.table_schema || '.' || c.table_name), '{}')
		FROM information_schema.columns c JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.column_name = 'deleted_at' AND t.table_type <> 'BASE TABLE' AND c.table_schema = ANY (current_schemas(false))`).Scan(&views); err != nil {
		t.Fatal(err)
	}
	if len(views) > 0 {
		t.Fatalf("views with a deleted_at column: %v", views)
	}
}

// The archive and the view that reads it must keep up with audit_logs. The view
// leaves out deleted_at (TestOnlyTablesHaveDeletedAt) and the deleted entries.
func TestAuditRelationsHaveTheSameColumns(t *testing.T) {
	f := newAuditFixture(t)
	columns := func(relation string) string {
		var out string
		if err := f.admin.QueryRow(f.ctx, `SELECT string_agg(attname || ' ' || format_type(atttypid, atttypmod), ', ' ORDER BY attname)
			FROM pg_attribute WHERE attrelid = to_regclass($1) AND attnum > 0 AND NOT attisdropped`, relation).Scan(&out); err != nil {
			t.Fatalf("%s: %v", relation, err)
		}
		return out
	}
	want := columns("audit_logs")
	if !strings.Contains(want, "seq_id") {
		t.Fatalf("audit_logs columns: %s", want)
	}
	for _, relation := range []string{"audit_logs_archive", "audit_log_history"} {
		got, want := columns(relation), want
		if relation == "audit_log_history" {
			want = strings.Replace(want, "deleted_at timestamp with time zone, ", "", 1)
		}
		if got != want {
			t.Errorf("%s has\n%s\nwant\n%s", relation, got, want)
		}
	}
}
