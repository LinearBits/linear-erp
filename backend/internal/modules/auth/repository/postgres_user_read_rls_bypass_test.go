package repository

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// zeroScanRow is a pgx.Row fake that sets every destination pointer to its
// zero value via reflection, so tests do not need to hardcode the full
// userColumns scan list.
type zeroScanRow struct{}

func (zeroScanRow) Scan(dest ...any) error {
	for _, d := range dest {
		v := reflect.ValueOf(d)
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			v.Elem().Set(reflect.Zero(v.Elem().Type()))
		}
	}
	return nil
}

// scopeCapturingUserPool is a minimal db.Pool fake that records the
// tenant.Scope in effect for each QueryRow call.
type scopeCapturingUserPool struct {
	dbpkg.Pool
	scopes []tenant.Scope
}

func (p *scopeCapturingUserPool) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	p.scopes = append(p.scopes, tenant.FromContext(ctx))
	return zeroScanRow{}
}

func (p *scopeCapturingUserPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), nil
}

// Repair (Phase 3, "public entry points"): FindByEmail and FindByID must
// bypass RLS exactly when no tenant is already known, since those
// pre-authentication flows discover the tenant from the row itself. When a tenant IS already known, they must stay scoped to it
// (never bypass) so an authenticated caller cannot read a foreign tenant's
// user by guessing an id/email.
func TestFindByEmail_BypassesRLSOnlyWhenTenantUnknown(t *testing.T) {
	pool := &scopeCapturingUserPool{}
	repo := &postgresUserRepository{db: pool}

	if _, err := repo.FindByEmail(context.Background(), "someone@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pool.scopes) != 1 || !pool.scopes[0].IsSuperAdmin() {
		t.Fatalf("expected bypass scope for tenant-unknown lookup, got %+v", pool.scopes)
	}

	pool.scopes = nil
	scopedCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})
	if _, err := repo.FindByEmail(scopedCtx, "someone@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pool.scopes) != 1 || pool.scopes[0].IsSuperAdmin() || pool.scopes[0].TenantID != "tenant-1" {
		t.Fatalf("expected scoped (non-bypass) lookup when tenant is known, got %+v", pool.scopes)
	}
}

func TestFindByID_BypassesRLSOnlyWhenTenantUnknown(t *testing.T) {
	pool := &scopeCapturingUserPool{}
	repo := &postgresUserRepository{db: pool}

	if _, err := repo.FindByID(context.Background(), "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pool.scopes) != 1 || !pool.scopes[0].IsSuperAdmin() {
		t.Fatalf("expected bypass scope for tenant-unknown lookup, got %+v", pool.scopes)
	}

	pool.scopes = nil
	scopedCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})
	if _, err := repo.FindByID(scopedCtx, "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pool.scopes) != 1 || pool.scopes[0].IsSuperAdmin() || pool.scopes[0].TenantID != "tenant-1" {
		t.Fatalf("expected scoped (non-bypass) lookup when tenant is known, got %+v", pool.scopes)
	}
}

// Sign-in reads preferences before any tenant is in scope; row security would
// hide the row, losing the saved settings and the authenticator check.
func TestGetUserPreferences_ScopesAnonymousReadToRequestedTenant(t *testing.T) {
	pool := &scopeCapturingUserPool{}
	repo := &postgresUserRepository{db: pool}

	_, _ = repo.GetUserPreferences(context.Background(), "tenant-a", "user-1")
	if len(pool.scopes) != 1 || pool.scopes[0].TenantID != "tenant-a" || pool.scopes[0].UserID != "user-1" {
		t.Fatalf("expected the read scoped to tenant-a/user-1, got %+v", pool.scopes)
	}

	pool.scopes = nil
	scoped := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-b", UserID: "user-1"})
	_, _ = repo.GetUserPreferences(scoped, "tenant-a", "user-1")
	if len(pool.scopes) != 1 || pool.scopes[0].TenantID != "tenant-b" {
		t.Fatalf("expected an already scoped request to keep its scope, got %+v", pool.scopes)
	}
}
