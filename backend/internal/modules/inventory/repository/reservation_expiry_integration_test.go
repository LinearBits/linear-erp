//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReservationExpiryJobReleasesExpiredHoldsOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	// Migration 000336.
	if _, err := pool.Exec(ctx, `ALTER TABLE stock_reservations
		ADD COLUMN IF NOT EXISTS reason text,
		ADD COLUMN IF NOT EXISTS released_at timestamp with time zone`); err != nil {
		t.Fatal(err)
	}

	tenantID := uuid.NewString()
	companyID := "co-" + uuid.NewString()
	productID := "p-" + uuid.NewString()
	warehouseID := "w-" + uuid.NewString()
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM stock_reservations WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM stock_levels WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM warehouses WHERE id = $1`, warehouseID)
		_, _ = pool.Exec(c, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = pool.Exec(c, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(c, `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	})
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Expiry Tenant')`, []any{tenantID}},
		{`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Expiry Co', 'USD')`, []any{companyID, tenantID}},
		{`INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Widget')`, []any{productID, tenantID, companyID}},
		{`INSERT INTO warehouses (id, tenant_id, company_id, name, code) VALUES ($1, $2::uuid, $3, 'Main', 'MAIN')`, []any{warehouseID, tenantID, companyID}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `
INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available, quantity_reserved)
VALUES ($1, $2::uuid, $3, $4, $5, 10, 3, 7)`, "sl-"+uuid.NewString(), tenantID, companyID, productID, warehouseID); err != nil {
		t.Fatal(err)
	}
	for _, h := range []struct {
		id      string
		qty     float64
		expires time.Time
	}{
		{"h-expired-1", 4, now.Add(-time.Hour)},
		{"h-expired-2", 1, now.Add(-time.Minute)},
		{"h-live", 2, now.Add(time.Hour)},
	} {
		if _, err := pool.Exec(ctx, `
INSERT INTO stock_reservations (id, tenant_id, company_id, product_id, warehouse_id, quantity, status, reference_id, expires_at)
VALUES ($1, $2::uuid, $3, $6, $7, $4, 'active', $1, $5)`, h.id+"-"+tenantID, tenantID, companyID, h.qty, h.expires, productID, warehouseID); err != nil {
			t.Fatal(err)
		}
	}

	job := NewReservationExpiryJob(pool, nil)
	job.now = func() time.Time { return now }
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	n, err := job.expireScope(scoped, tenantID, companyID, now)
	if err != nil || n != 2 {
		t.Fatalf("first run released %d, err %v; want 2", n, err)
	}
	n, err = job.expireScope(scoped, tenantID, companyID, now)
	if err != nil || n != 0 {
		t.Fatalf("second run released %d, err %v; want 0", n, err)
	}

	var reserved, available float64
	if err := pool.QueryRow(ctx, `SELECT quantity_reserved::float8, quantity_available::float8 FROM stock_levels WHERE tenant_id = $1::uuid`, tenantID).
		Scan(&reserved, &available); err != nil {
		t.Fatal(err)
	}
	if reserved != 2 || available != 8 {
		t.Fatalf("reserved/available = %v/%v, want 2/8", reserved, available)
	}
	var active int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM stock_reservations WHERE tenant_id = $1::uuid AND status = 'active'`, tenantID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 1 {
		t.Fatalf("active holds = %d, want 1", active)
	}
}

// Companies that switched inventory off keep their expired holds. However many
// they are, they do not take the turn of a company that uses it.
func TestReservationExpiryJobIsNotHeldUpByCompaniesWithInventoryOff(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	off, on := uuid.MustParse("00000000-0000-4000-8000-"+uuid.NewString()[24:]).String(), "ffffffff-ffff-4fff-8fff-"+uuid.NewString()[24:]
	for tenantID, companies := range map[string]int{off: reservationExpiryScopePage, on: 1} {
		t.Cleanup(func() {
			for _, table := range []string{"stock_reservations", "stock_levels", "warehouses", "products", "companies"} {
				_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1::uuid`, tenantID)
			}
			_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
		})
		for _, sql := range []string{
			`INSERT INTO tenants (id, name) SELECT $1::uuid, 'Expiry' WHERE $2::int > 0`,
			`INSERT INTO companies (id, tenant_id, name, currency) SELECT $1 || '-' || n, $1::uuid, 'Co ' || n, 'USD' FROM generate_series(1, $2::int) n`,
			`INSERT INTO products (id, tenant_id, company_id, name) SELECT 'p-' || $1 || '-' || n, $1::uuid, $1 || '-' || n, 'Widget' FROM generate_series(1, $2::int) n`,
			`INSERT INTO warehouses (id, tenant_id, company_id, name, code) SELECT 'w-' || $1 || '-' || n, $1::uuid, $1 || '-' || n, 'Main', 'MAIN' FROM generate_series(1, $2::int) n`,
			`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available, quantity_reserved)
				SELECT 's-' || $1 || '-' || n, $1::uuid, $1 || '-' || n, 'p-' || $1 || '-' || n, 'w-' || $1 || '-' || n, 10, 9, 1 FROM generate_series(1, $2::int) n`,
			`INSERT INTO stock_reservations (id, tenant_id, company_id, product_id, warehouse_id, quantity, status, reference_id, expires_at)
				SELECT 'h-' || $1 || '-' || n, $1::uuid, $1 || '-' || n, 'p-' || $1 || '-' || n, 'w-' || $1 || '-' || n, 1, 'active', 'cart', now() - interval '1 hour' FROM generate_series(1, $2::int) n`,
		} {
			if _, err := pool.Exec(ctx, sql, tenantID, companies); err != nil {
				t.Fatalf("%v\n%s", err, sql)
			}
		}
	}
	job := NewReservationExpiryJob(pool, func(_ context.Context, tenantID, _ string) bool { return tenantID != off })
	if _, err := job.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var held float64
	if err := pool.QueryRow(ctx, `SELECT quantity_reserved::float8 FROM stock_levels WHERE tenant_id = $1::uuid`, on).Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Fatalf("the company with inventory on still holds %v of an abandoned cart", held)
	}
}
