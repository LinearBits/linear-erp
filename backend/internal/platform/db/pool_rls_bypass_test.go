package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var errRecorded = errors.New("recorded")

// routeRecorder records which pool an operation reached and fails it.
type routeRecorder struct{ calls []string }

func (p *routeRecorder) Query(context.Context, string, ...any) (pgx.Rows, error) {
	p.calls = append(p.calls, "query")
	return nil, errRecorded
}

func (p *routeRecorder) QueryRow(context.Context, string, ...any) pgx.Row {
	p.calls = append(p.calls, "query_row")
	return errRow{err: errRecorded}
}

func (p *routeRecorder) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	p.calls = append(p.calls, "exec")
	return pgconn.CommandTag{}, errRecorded
}

func (p *routeRecorder) Begin(ctx context.Context) (pgx.Tx, error) {
	return p.BeginTx(ctx, pgx.TxOptions{})
}

func (p *routeRecorder) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	p.calls = append(p.calls, "begin")
	return nil, errRecorded
}

func runEachOperation(ctx context.Context, pool Pool) []error {
	rows, qErr := pool.Query(ctx, "SELECT 1")
	if rows != nil {
		rows.Close()
	}
	rowErr := pool.QueryRow(ctx, "SELECT 1").Scan()
	_, execErr := pool.Exec(ctx, "SELECT 1")
	_, beginErr := pool.BeginTx(ctx, pgx.TxOptions{})
	return []error{qErr, rowErr, execErr, beginErr}
}

func TestRLSPoolRoutesCrossTenantScopesToTheBypassPool(t *testing.T) {
	tenantPool, bypassPool := &routeRecorder{}, &routeRecorder{}
	pool := NewRLSPool(tenantPool, WithBypassPool(bypassPool))

	for _, err := range runEachOperation(tenant.BypassContext(context.Background()), pool) {
		if !errors.Is(err, errRecorded) {
			t.Fatalf("got %v, want the bypass pool's error", err)
		}
	}
	if len(tenantPool.calls) != 0 {
		t.Fatalf("cross-tenant scope reached the tenant pool: %v", tenantPool.calls)
	}
	if want := []string{"query", "query_row", "exec", "begin"}; len(bypassPool.calls) != len(want) {
		t.Fatalf("bypass pool calls = %v, want %v", bypassPool.calls, want)
	}

	tenantCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "11111111-1111-4111-8111-111111111111", Role: "platform_admin"})
	_, _ = pool.BeginTx(tenantCtx, pgx.TxOptions{})
	if len(tenantPool.calls) != 1 || len(bypassPool.calls) != 4 {
		t.Fatalf("a platform admin with a tenant left the tenant pool: tenant=%v bypass=%v", tenantPool.calls, bypassPool.calls)
	}
}

func TestRLSPoolWithoutBypassPoolRefusesCrossTenantScopes(t *testing.T) {
	tenantPool := &routeRecorder{}
	pool := NewRLSPool(tenantPool)
	for _, err := range runEachOperation(tenant.BypassContext(context.Background()), pool) {
		if !errors.Is(err, ErrNoBypassPool) {
			t.Fatalf("got %v, want ErrNoBypassPool", err)
		}
	}
	if len(tenantPool.calls) != 0 {
		t.Fatalf("cross-tenant scope reached the tenant pool: %v", tenantPool.calls)
	}
}
