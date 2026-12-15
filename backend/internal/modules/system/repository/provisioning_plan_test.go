package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
)

func TestInsertNullCompanyTenantModulesSQL(t *testing.T) {
	core := insertNullCompanyTenantModulesSQL("m.is_core = true AND m.deleted_at IS NULL", false)
	if !strings.Contains(core, "NOT (m.code = ANY($3::text[])), 'active', 'included'") || !strings.Contains(core, "company_id") {
		t.Fatalf("core seed must start the off-list modules disabled: %s", core)
	}
	if strings.Contains(core, "company_id IS NULL") {
		t.Fatal("core seed should not require a null company row")
	}
	if !strings.Contains(insertNullCompanyTenantModulesSQL("m.is_core", true), "company_id IS NULL") {
		t.Fatal("matchNullCompany must restrict the existence check to tenant-wide rows")
	}
}

type planMockPool struct {
	queryFunc    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFunc func(ctx context.Context, sql string, args ...any) pgx.Row
	execFunc     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (m *planMockPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if m.execFunc != nil {
		return m.execFunc(ctx, sql, args...)
	}
	return pgconn.NewCommandTag("INSERT 0"), nil
}

func (m *planMockPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if m.queryFunc != nil {
		return m.queryFunc(ctx, sql, args...)
	}
	return nil, nil
}

type codeRows struct {
	pgx.Rows
	codes []string
	i     int
}

func (r *codeRows) Next() bool { r.i++; return r.i <= len(r.codes) }
func (r *codeRows) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.codes[r.i-1]
	return nil
}
func (r *codeRows) Close()     {}
func (r *codeRows) Err() error { return nil }

func TestSeedCoreTenantModulesStartsOptionalAppsOff(t *testing.T) {
	var args []any
	repo := &PostgresRepository{RepoBase: postgres.RepoBase{Pool: &planMockPool{
		queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			return &codeRows{codes: []string{"pos", "hr", "accounting", "auth", "ai", "loyalty", "giftcards", "promotions", "budgeting"}}, nil
		},
		execFunc: func(_ context.Context, _ string, values ...any) (pgconn.CommandTag, error) {
			args = append([]any{}, values...)
			return pgconn.NewCommandTag("INSERT 9"), nil
		},
	}}}
	if err := repo.SeedCoreTenantModules(context.Background(), "tenant-1", "user-1"); err != nil {
		t.Fatal(err)
	}
	if len(args) != 3 {
		t.Fatalf("expected tenant, actor, off codes, got %#v", args)
	}
	off := strings.Join(args[2].([]string), ",")
	if off != "loyalty,giftcards,promotions,budgeting" {
		t.Fatalf("off codes = %q, want only the optional apps", off)
	}
}

func (m *planMockPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if m.queryRowFunc != nil {
		return m.queryRowFunc(ctx, sql, args...)
	}
	return planMockRow{}
}

func (m *planMockPool) Begin(ctx context.Context) (pgx.Tx, error) {
	return nil, nil
}

func (m *planMockPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return m.Begin(ctx)
}

type planMockRow struct {
	scanFunc func(dest ...any) error
}

func (r planMockRow) Scan(dest ...any) error {
	if r.scanFunc != nil {
		return r.scanFunc(dest...)
	}
	return nil
}

func TestSeedCompanyModulesEnablesShopEssentialsOnly(t *testing.T) {
	var insertSQL string
	var args []any
	repo := &PostgresRepository{RepoBase: postgres.RepoBase{Pool: &planMockPool{
		execFunc: func(_ context.Context, sql string, values ...any) (pgconn.CommandTag, error) {
			insertSQL = sql
			args = append([]any{}, values...)
			return pgconn.NewCommandTag("INSERT 3"), nil
		},
	}}}

	if err := repo.SeedCompanyModules(context.Background(), "tenant-1", "company-1", "user-1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(insertSQL, "m.code = ANY($4::text[])") {
		t.Fatalf("new companies must seed only shop essentials: %s", insertSQL)
	}
	// The seed-set filter must gate the FROM/WHERE, not merely compute the
	// enabled column: a disabled company row for every optional app shadows any
	// tenant-wide (platform-admin) module toggle so it never reaches the tenant.
	if !strings.Contains(insertSQL, "AND m.code = ANY($4::text[])") {
		t.Fatalf("company seed must insert rows ONLY for seed-set modules (WHERE filter), else optional apps get shadow rows: %s", insertSQL)
	}
	if strings.Contains(insertSQL, "true, 'active'") {
		t.Fatalf("optional apps must not be inserted enabled: %s", insertSQL)
	}
	if len(args) != 4 {
		t.Fatalf("expected tenant, company, actor, seed codes, got %#v", args)
	}
}

func TestAttachOwnerToTenantFailsClosedOnTenantConflict(t *testing.T) {
	var query string
	repo := &PostgresRepository{RepoBase: postgres.RepoBase{Pool: &planMockPool{
		execFunc: func(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
			query = sql
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	}}}

	err := repo.AttachOwnerToTenant(context.Background(), "user-1", "tenant-1", "company-1")
	if !errors.Is(err, ErrOwnerTenantConflict) {
		t.Fatalf("error = %v, want ErrOwnerTenantConflict", err)
	}
	if !strings.Contains(query, "tenant_id IS NULL OR tenant_id = $2::uuid") {
		t.Fatalf("owner update lacks tenant compare-and-set guard: %s", query)
	}
	for _, required := range []string{"default_tenant_id = $2::uuid", "default_company_id = $3::text"} {
		if !strings.Contains(query, required) {
			t.Fatalf("owner update lacks default-scope compare-and-set guard %q: %s", required, query)
		}
	}
}

func TestLockProvisioningOwnerUsesTransactionScopedAdvisoryLock(t *testing.T) {
	var query string
	var args []any
	locked := true
	repo := &PostgresRepository{RepoBase: postgres.RepoBase{Pool: &planMockPool{
		queryRowFunc: func(_ context.Context, sql string, values ...any) pgx.Row {
			query = sql
			args = append([]any{}, values...)
			return planMockRow{scanFunc: func(dest ...any) error {
				*dest[0].(*bool) = locked
				return nil
			}}
		},
	}}}

	if err := repo.LockProvisioningOwner(context.Background(), "user-1"); err != nil {
		t.Fatalf("LockProvisioningOwner: %v", err)
	}
	if !strings.Contains(query, "pg_try_advisory_xact_lock") || !strings.Contains(query, "hashtextextended") ||
		!strings.Contains(query, "system:provision:") {
		t.Fatalf("lock query = %s", query)
	}
	if len(args) != 1 || args[0] != "user-1" {
		t.Fatalf("lock args = %v", args)
	}
	locked = false
	if err := repo.LockProvisioningOwner(context.Background(), "user-1"); !errors.Is(err, ErrWorkspaceProvisioningInProgress) {
		t.Fatalf("contended LockProvisioningOwner: %v, want a retry", err)
	}
}
