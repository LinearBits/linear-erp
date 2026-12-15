package jobs

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type softDeleteTableRows struct {
	tables [][2]string
	index  int
}

func (r *softDeleteTableRows) Close()                                       {}
func (r *softDeleteTableRows) Err() error                                   { return nil }
func (r *softDeleteTableRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT") }
func (r *softDeleteTableRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *softDeleteTableRows) Values() ([]any, error)                       { return nil, nil }
func (r *softDeleteTableRows) RawValues() [][]byte                          { return nil }
func (r *softDeleteTableRows) Conn() *pgx.Conn                              { return nil }
func (r *softDeleteTableRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

func (r *softDeleteTableRows) Next() bool {
	r.index++
	return r.index < len(r.tables)
}

func (r *softDeleteTableRows) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.tables[r.index][0]
	*(dest[1].(*string)) = r.tables[r.index][1]
	return nil
}

type softDeletePurgePool struct {
	dbpkg.Pool
	rows       pgx.Rows
	execErrors map[string]error
	executed   []string
}

func (p *softDeletePurgePool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ctid") {
		// The row-by-row fallback of a table blocked by a foreign key: no rows here.
		return &softDeleteTableRows{index: -1}, nil
	}
	return p.rows, nil
}

func (p *softDeletePurgePool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	for table, err := range p.execErrors {
		if strings.Contains(sql, `"`+table+`"`) {
			p.executed = append(p.executed, table)
			return pgconn.CommandTag{}, err
		}
	}
	for _, table := range []string{"first_failure", "successful_table", "later_failure"} {
		if strings.Contains(sql, `"`+table+`"`) {
			p.executed = append(p.executed, table)
			break
		}
	}
	return pgconn.NewCommandTag("DELETE 1"), nil
}

// purgeAnyTable lets the purge touch the fixtures' made-up tables, which no
// ERP suite owns.
func purgeAnyTable(t *testing.T) {
	t.Helper()
	prev := softDeletePurgeable
	softDeletePurgeable = func(string) (bool, error) { return true, nil }
	t.Cleanup(func() { softDeletePurgeable = prev })
}

func TestPurgeOldSoftDeletes_AggregatesFailuresAndContinues(t *testing.T) {
	purgeAnyTable(t)
	firstErr := errors.New("first purge failed")
	laterErr := errors.New("later purge failed")
	pool := &softDeletePurgePool{
		rows: &softDeleteTableRows{
			tables: [][2]string{
				{"public", "first_failure"},
				{"public", "successful_table"},
				{"public", "later_failure"},
			},
			index: -1,
		},
		execErrors: map[string]error{
			"first_failure": firstErr,
			"later_failure": laterErr,
		},
	}

	err := purgeOldSoftDeletes(context.Background(), pool, 90, slog.Default())
	if !errors.Is(err, firstErr) || !errors.Is(err, laterErr) {
		t.Fatalf("expected aggregate error to contain both failures, got %v", err)
	}
	if got, want := strings.Join(pool.executed, ","), "first_failure,successful_table,later_failure"; got != want {
		t.Fatalf("executed tables = %q, want %q", got, want)
	}
	if !strings.Contains(err.Error(), "public.first_failure") || !strings.Contains(err.Error(), "public.later_failure") {
		t.Fatalf("aggregate error must identify failed tables, got %v", err)
	}
}

func TestPurgeOldSoftDeletes_DefersRowsStillReferencedByForeignKeys(t *testing.T) {
	purgeAnyTable(t)
	pool := &softDeletePurgePool{
		rows: &softDeleteTableRows{
			tables: [][2]string{
				{"public", "blocked_parent"},
				{"public", "successful_table"},
			},
			index: -1,
		},
		execErrors: map[string]error{
			"blocked_parent": &pgconn.PgError{
				Code:           "23503",
				ConstraintName: "child_parent_id_fkey",
			},
		},
	}

	if err := purgeOldSoftDeletes(context.Background(), pool, 90, slog.Default()); err != nil {
		t.Fatalf("foreign-key-blocked rows should be deferred, got %v", err)
	}
	if got, want := strings.Join(pool.executed, ","), "blocked_parent,successful_table"; got != want {
		t.Fatalf("executed tables = %q, want %q", got, want)
	}
}

// The ERP shares Pad's database: a table no ERP suite owns is Pad's, and its
// soft-deleted rows are never purged.
func TestPurgeOldSoftDeletes_SkipsTablesTheERPDoesNotOwn(t *testing.T) {
	prev := softDeletePurgeable
	softDeletePurgeable = func(table string) (bool, error) { return table == "successful_table", nil }
	t.Cleanup(func() { softDeletePurgeable = prev })
	pool := &softDeletePurgePool{
		rows: &softDeleteTableRows{
			tables: [][2]string{{"public", "first_failure"}, {"commerce", "successful_table"}, {"public", "later_failure"}},
			index:  -1,
		},
	}
	if err := purgeOldSoftDeletes(context.Background(), pool, 90, slog.Default()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if got := strings.Join(pool.executed, ","); got != "successful_table" {
		t.Fatalf("purged %q, want only the ERP table", got)
	}
}

func TestOwnedByERPKnowsERPTablesOnly(t *testing.T) {
	for table, want := range map[string]bool{
		"approval_token_nonces": true, // an ERP ledger (suites.tableOwners)
		"journal_post_requests": true,
		"profiles":              false, // Pad's
		"zz_not_a_table":        false,
	} {
		got, err := ownedByERP(table)
		if err != nil || got != want {
			t.Fatalf("ownedByERP(%q) = %v, %v; want %v", table, got, err, want)
		}
	}
}

// A live document without owner_id is a knowledge-base article or an entity
// attachment, not an orphaned upload: only soft-deleted documents are purged.
func TestPurgeDeletedDocuments_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)

	// Clean up any test records from prior runs
	_, _ = db.Exec(ctx, `DELETE FROM document_versions WHERE id LIKE 'test-version-%'`)
	_, _ = db.Exec(ctx, `DELETE FROM documents WHERE id LIKE 'test-doc-%'`)
	tenantID := uuid.NewString()
	companyID := "test-company-" + uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Retention test tenant')`, tenantID); err != nil {
		t.Fatalf("insert test tenant: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = db.Exec(cleanupCtx, `DELETE FROM document_versions WHERE id LIKE 'test-version-%'`)
		_, _ = db.Exec(cleanupCtx, `DELETE FROM documents WHERE id LIKE 'test-doc-%'`)
		_, _ = db.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Retention test company', 'USD')`, companyID, tenantID); err != nil {
		t.Fatalf("insert test company: %v", err)
	}

	// Create test documents
	// 1. Live document without an owner, older than the cutoff (time.Now() - 30 days)
	oldCutoff := time.Now().UTC().AddDate(0, 0, -35)
	_, err := db.Exec(ctx, `
		INSERT INTO documents (id, tenant_id, company_id, owner_id, title, status, created_at, deleted_at)
		VALUES ('test-doc-orphan-old', $1, $2, NULL, 'Old ownerless doc', 'active', $3, NULL)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old orphan doc: %v", err)
	}

	_, err = db.Exec(ctx, `
		INSERT INTO document_versions (id, tenant_id, company_id, document_id, version_number, content, created_at)
		VALUES ('test-version-orphan-old', $1, $2, 'test-doc-orphan-old', '1', '{}'::jsonb, $3)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old orphan doc version: %v", err)
	}

	// 2. Live document without an owner, newer than the cutoff
	newCutoff := time.Now().UTC().AddDate(0, 0, -10)
	_, err = db.Exec(ctx, `
		INSERT INTO documents (id, tenant_id, company_id, owner_id, title, status, created_at, deleted_at)
		VALUES ('test-doc-orphan-new', $1, $2, NULL, 'New ownerless doc', 'active', $3, NULL)
	`, tenantID, companyID, newCutoff)
	if err != nil {
		t.Fatalf("insert new orphan doc: %v", err)
	}

	_, err = db.Exec(ctx, `
		INSERT INTO document_versions (id, tenant_id, company_id, document_id, version_number, content, created_at)
		VALUES ('test-version-orphan-new', $1, $2, 'test-doc-orphan-new', '1', '{}'::jsonb, $3)
	`, tenantID, companyID, newCutoff)
	if err != nil {
		t.Fatalf("insert new orphan doc version: %v", err)
	}

	// 3. Soft-deleted document older than cutoff
	_, err = db.Exec(ctx, `
		INSERT INTO documents (id, tenant_id, company_id, owner_id, title, status, created_at, deleted_at)
		VALUES ('test-doc-softdeleted-old', $1, $2, NULL, 'Old SoftDeleted Doc', 'active', $3, $3)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old soft deleted doc: %v", err)
	}

	_, err = db.Exec(ctx, `
		INSERT INTO document_versions (id, tenant_id, company_id, document_id, version_number, content, created_at)
		VALUES ('test-version-softdeleted-old', $1, $2, 'test-doc-softdeleted-old', '1', '{}'::jsonb, $3)
	`, tenantID, companyID, oldCutoff)
	if err != nil {
		t.Fatalf("insert old soft deleted doc version: %v", err)
	}

	// Run purgeDeletedDocuments with a 30-day retention
	err = purgeDeletedDocuments(ctx, db, 30)
	if err != nil {
		t.Fatalf("purgeDeletedDocuments failed: %v", err)
	}

	// The old live document and its version are kept
	var count int
	err = db.QueryRow(ctx, "SELECT COUNT(*) FROM documents WHERE id = 'test-doc-orphan-old'").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected live test-doc-orphan-old to be kept, got count=%d", count)
	}

	err = db.QueryRow(ctx, "SELECT COUNT(*) FROM document_versions WHERE id = 'test-version-orphan-old'").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected test-version-orphan-old to be kept, got count=%d", count)
	}

	// The new live document and its version are kept
	err = db.QueryRow(ctx, "SELECT COUNT(*) FROM documents WHERE id = 'test-doc-orphan-new'").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected test-doc-orphan-new to exist, got count=%d", count)
	}

	err = db.QueryRow(ctx, "SELECT COUNT(*) FROM document_versions WHERE id = 'test-version-orphan-new'").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected test-version-orphan-new to exist, got count=%d", count)
	}

	// Verify old soft-deleted document and its version were deleted
	err = db.QueryRow(ctx, "SELECT COUNT(*) FROM documents WHERE id = 'test-doc-softdeleted-old'").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("expected test-doc-softdeleted-old to be deleted, got count=%d", count)
	}

	err = db.QueryRow(ctx, "SELECT COUNT(*) FROM document_versions WHERE id = 'test-version-softdeleted-old'").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("expected test-version-softdeleted-old to be deleted, got count=%d", count)
	}

}
