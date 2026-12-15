package repository

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// recordingPool records statements and returns the declared table columns.
type recordingPool struct {
	execSQL  []string
	querySQL []string
	execTag  pgconn.CommandTag
	execErr  error
	queryRow pgx.Row
	columns  map[string]bool
}

func (p *recordingPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if !strings.Contains(sql, "information_schema.columns") {
		return nil, errNotImplementedRecording
	}
	p.querySQL = append(p.querySQL, sql)
	var names []string
	for name, exists := range p.columns {
		if exists {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return &recordingColumnRows{names: names}, nil
}

func (p *recordingPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	p.querySQL = append(p.querySQL, sql)
	if p.queryRow != nil {
		return p.queryRow
	}
	return jsonScanRow{err: pgx.ErrNoRows}
}

func (p *recordingPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execSQL = append(p.execSQL, sql)
	return p.execTag, p.execErr
}

func (p *recordingPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errNotImplementedRecording
}

func (p *recordingPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

var errNotImplementedRecording = errorString("not implemented")

type errorString string

func (e errorString) Error() string { return string(e) }

type recordingColumnRows struct {
	pgx.Rows
	names []string
	index int
}

func (r *recordingColumnRows) Close()     {}
func (r *recordingColumnRows) Err() error { return nil }
func (r *recordingColumnRows) Next() bool {
	if r.index >= len(r.names) {
		return false
	}
	r.index++
	return true
}
func (r *recordingColumnRows) Scan(dest ...any) error {
	if len(dest) != 1 || r.index == 0 {
		return errorString("unexpected column scan")
	}
	value, ok := dest[0].(*string)
	if !ok {
		return errorString("unexpected scan destination type")
	}
	*value = r.names[r.index-1]
	return nil
}

// newDeletePolicyRepo builds a PostgresEntityRepository backed by a recording
// pool, the same construction shape the package's other repo tests use.
func newDeletePolicyRepo(pool *recordingPool) *PostgresEntityRepository {
	return &PostgresEntityRepository{db: pool}
}

func deletePolicyScope() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
}

func sqlsContainDelete(stmts []string) bool {
	for _, s := range stmts {
		if strings.Contains(strings.ToUpper(s), "DELETE FROM") {
			return true
		}
	}
	return false
}

func lastUpdateSQL(stmts []string) string {
	for i := len(stmts) - 1; i >= 0; i-- {
		if strings.HasPrefix(strings.TrimSpace(strings.ToUpper(stmts[i])), "UPDATE ") {
			return stmts[i]
		}
	}
	return ""
}

func TestDelete_VoidableEntity_RejectsWithConflictAndNoDeleteSQL(t *testing.T) {
	const entity = "fake_voidable_delete_entity"
	const table = "fake_voidable_delete_entities"
	const id = "11111111-1111-1111-1111-111111111111"
	// Register the backing table so resolveTable succeeds, and a Voidable-only
	// Behavior so DeleteStrategyFor returns DeleteRejectVoid.
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	entitypolicy.Register(entity, entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		Voidable:      true,
	})

	pool := &recordingPool{}
	repo := newDeletePolicyRepo(pool)

	ok, err := repo.Delete(deletePolicyScope(), entity, id)
	if err == nil {
		t.Fatalf("expected error deleting voidable entity, got nil (ok=%v)", ok)
	}
	if !apperr.IsConflict(err) {
		t.Fatalf("expected apperr.Conflict, got code=%v err=%v", apperr.ToCode(err), err)
	}
	if ok {
		t.Fatalf("expected ok=false for rejected delete")
	}
	if len(pool.execSQL) != 0 {
		t.Fatalf("expected NO SQL executed for voidable reject, got: %v", pool.execSQL)
	}
	if sqlsContainDelete(pool.execSQL) {
		t.Fatalf("voidable entity must never issue a DELETE; got: %v", pool.execSQL)
	}
}

func TestDelete_ArchiveOnlyEntity_RejectsWithConflictAndNoDeleteSQL(t *testing.T) {
	const entity = "fake_archive_only_delete_entity"
	const table = "fake_archive_only_delete_entities"
	const id = "11111111-1111-1111-1111-111111111111"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	// Archivable but NOT SoftDeletable => DeleteRejectArchive.
	entitypolicy.Register(entity, entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		Archivable:    true,
	})

	pool := &recordingPool{}
	repo := newDeletePolicyRepo(pool)

	ok, err := repo.Delete(deletePolicyScope(), entity, id)
	if err == nil {
		t.Fatalf("expected error deleting archive-only entity, got nil (ok=%v)", ok)
	}
	if !apperr.IsConflict(err) {
		t.Fatalf("expected apperr.Conflict, got code=%v err=%v", apperr.ToCode(err), err)
	}
	if ok {
		t.Fatalf("expected ok=false for rejected delete")
	}
	if len(pool.execSQL) != 0 {
		t.Fatalf("expected NO SQL executed for archive-only reject, got: %v", pool.execSQL)
	}
	if sqlsContainDelete(pool.execSQL) {
		t.Fatalf("archive-only entity must never issue a DELETE; got: %v", pool.execSQL)
	}
}

// TestDelete_PlainEntity_IssuesHardDelete is the positive control: a plain
// entity with no lifecycle traits must reach the DELETE path, proving the
// reject cases above short-circuit by policy rather than by harness wiring.
func TestDelete_PlainEntity_IssuesHardDelete(t *testing.T) {
	const entity = "fake_plain_delete_entity"
	const table = "fake_plain_delete_entities"
	const id = "11111111-1111-1111-1111-111111111111"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	entitypolicy.Register(entity, entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
	})

	pool := &recordingPool{execTag: pgconn.NewCommandTag("DELETE 1")}
	repo := newDeletePolicyRepo(pool)

	ok, err := repo.Delete(deletePolicyScope(), entity, id)
	if err != nil {
		t.Fatalf("unexpected error deleting plain entity: %v", err)
	}
	if !ok {
		t.Fatalf("expected ok=true (rows affected) for hard delete")
	}
	if !sqlsContainDelete(pool.execSQL) {
		t.Fatalf("expected a DELETE statement for plain entity, got: %v", pool.execSQL)
	}
}

func TestArchiveAndRestore_OmitUnavailableOptionalColumns(t *testing.T) {
	const entity = "fake_sparse_archive_entity"
	const table = "fake_sparse_archive_entities"
	const id = "11111111-1111-1111-1111-111111111111"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	entitypolicy.Register(entity, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})

	pool := &recordingPool{columns: map[string]bool{"archived_by_id": true}}
	repo := newDeletePolicyRepo(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t-1", CompanyID: "c-1", UserID: "u-1",
	})

	if _, err := repo.Archive(ctx, entity, id, "retired"); !apperr.IsNotFound(err) {
		t.Fatalf("expected terminal not-found from recording row, got %v", err)
	}
	archiveSQL := lastUpdateSQL(pool.querySQL)
	if !strings.Contains(archiveSQL, "archived_by_id") || strings.Contains(archiveSQL, "archive_reason") {
		t.Fatalf("archive SQL did not respect available columns: %s", archiveSQL)
	}

	if _, err := repo.Restore(ctx, entity, id); !apperr.IsNotFound(err) {
		t.Fatalf("expected terminal not-found from recording row, got %v", err)
	}
	restoreSQL := lastUpdateSQL(pool.querySQL)
	for _, unavailable := range []string{"deleted_at", "archive_reason"} {
		if strings.Contains(restoreSQL, unavailable) {
			t.Fatalf("restore SQL referenced unavailable %s column: %s", unavailable, restoreSQL)
		}
	}
}

func TestVoid_SetsVoidFlagAndOmitsUnavailableReason(t *testing.T) {
	const entity = "fake_sparse_void_entity"
	const table = "fake_sparse_void_entities"
	const id = "11111111-1111-1111-1111-111111111111"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	entitypolicy.Register(entity, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Voidable: true})

	pool := &recordingPool{columns: map[string]bool{
		"status": true, "voided": true, "voided_by_id": true,
	}}
	repo := newDeletePolicyRepo(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t-1", CompanyID: "c-1", UserID: "u-1",
	})

	if _, err := repo.Void(ctx, entity, id, "duplicate"); !apperr.IsNotFound(err) {
		t.Fatalf("expected terminal not-found from recording row, got %v", err)
	}
	voidSQL := lastUpdateSQL(pool.querySQL)
	for _, required := range []string{"status = 'voided'", "voided = TRUE", "voided_by_id"} {
		if !strings.Contains(voidSQL, required) {
			t.Fatalf("void SQL missing %q: %s", required, voidSQL)
		}
	}
	if strings.Contains(voidSQL, "void_reason") {
		t.Fatalf("void SQL referenced unavailable void_reason column: %s", voidSQL)
	}
}
