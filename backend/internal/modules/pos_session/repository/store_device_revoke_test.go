package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

type deviceLoadCapturePool struct {
	sql  string
	args []any
}

func (p *deviceLoadCapturePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (p *deviceLoadCapturePool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.sql = sql
	p.args = args
	return errRow{err: pgx.ErrNoRows}
}

func (p *deviceLoadCapturePool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (p *deviceLoadCapturePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *deviceLoadCapturePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

// revokeTestPool is a minimal db.Pool fake for the revoke UPDATE ... RETURNING:
// it answers with the revoked device's company, or with no row when company is
// empty, so RevokeDevice's no-match handling can be exercised without a real
// Postgres connection. Exec records the upsert SaveDevice runs.
type revokeTestPool struct {
	company string
	execSQL string
}

func (p *revokeTestPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (p *revokeTestPool) QueryRow(context.Context, string, ...any) pgx.Row {
	if p.company == "" {
		return errRow{err: pgx.ErrNoRows}
	}
	return deviceRow{values: []any{p.company}}
}

func (p *revokeTestPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execSQL = sql
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (p *revokeTestPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *revokeTestPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

// Repair (POS device load/revoke company scoping): RevokeDevice must not
// report success when the UPDATE touches zero rows — a wrong-company IDOR
// attempt or a nonexistent device id must surface as an error, not a silent
// no-op success (the caller previously had no way to distinguish "revoked"
// from "nothing happened").
func TestRevokeDevice_ZeroRowsAffectedIsError(t *testing.T) {
	store, _ := newAttemptStore(t)
	store.Db = &revokeTestPool{}

	_, err := store.RevokeDevice(context.Background(), "tenant-1", "company-a", "device-1")
	if err == nil {
		t.Fatal("expected error when RevokeDevice affects zero rows")
	}
	// A refused unbind (another company's terminal, an unknown id) must leave
	// the device's tokens valid: the epoch is bumped only for a revoked row.
	if epoch, err := store.CurrentDeviceEpoch(context.Background(), "device-1"); err != nil || epoch != 0 {
		t.Fatalf("refused revoke bumped the device epoch to %d (%v)", epoch, err)
	}
}

func TestLoadDeviceFromDB_CompanyFilterInSQL(t *testing.T) {
	pool := &deviceLoadCapturePool{}
	store := &Store{Db: pool}

	_, _ = store.loadDeviceFromDB(context.Background(), "tenant-1", "company-a", "device-1")
	if !strings.Contains(pool.sql, "company_id = $3") {
		t.Fatalf("expected company_id predicate, got:\n%s", pool.sql)
	}
	if len(pool.args) < 3 || pool.args[2] != "company-a" {
		t.Fatalf("args=%v, want company-a as third bind", pool.args)
	}
}

func TestRevokeDevice_OneRowAffectedSucceeds(t *testing.T) {
	store, _ := newAttemptStore(t)
	store.Db = &revokeTestPool{company: "company-a"}

	// A tenant-wide caller has no company in scope: the device's own comes back.
	company, err := store.RevokeDevice(context.Background(), "tenant-1", "", "device-1")
	if err != nil || company != "company-a" {
		t.Fatalf("RevokeDevice = %q, %v; want company-a", company, err)
	}
	if epoch, err := store.CurrentDeviceEpoch(context.Background(), "device-1"); err != nil || epoch != 1 {
		t.Fatalf("revoke left the device epoch at %d (%v), want 1", epoch, err)
	}
}

// A login or verify that loaded the device just before an unbind saves it
// afterwards; that upsert must not write the revoked row back as active.
func TestSaveDevice_LeavesARevokedDeviceRevoked(t *testing.T) {
	pool := &revokeTestPool{}
	store := &Store{Db: pool}

	if err := store.SaveDevice(context.Background(), types.DeviceRecord{ID: "device-1", TenantID: "tenant-1", Status: "active"}); err != nil {
		t.Fatalf("SaveDevice: %v", err)
	}
	if !strings.Contains(pool.execSQL, "WHERE pos_devices.status <> 'revoked'") {
		t.Fatalf("device upsert can reactivate a revoked device:\n%s", pool.execSQL)
	}
}
