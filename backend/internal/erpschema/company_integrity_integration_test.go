//go:build integration

package erpschema_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// integrityFixture is one tenant with two companies, each with a product, an
// employee and a ticket, on the integration database. It is removed after
// the test.
type integrityFixture struct {
	pool               *pgxpool.Pool
	tenant             string
	companyA, companyB string
	productA, productB string
	employeeB          string
	ticketA, ticketB   string
}

func newIntegrityFixture(t *testing.T, ctx context.Context) integrityFixture {
	t.Helper()
	pool := testutil.OpenIntegrationPool(t, ctx)
	f := integrityFixture{
		pool:      pool,
		tenant:    uuid.NewString(),
		companyA:  "integrity-a-" + uuid.NewString(),
		companyB:  "integrity-b-" + uuid.NewString(),
		productA:  uuid.NewString(),
		productB:  uuid.NewString(),
		employeeB: uuid.NewString(),
		ticketA:   uuid.NewString(),
		ticketB:   uuid.NewString(),
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM pos_kitchen_tickets WHERE tenant_id = $1`,
			`DELETE FROM employee_certifications WHERE tenant_id = $1`,
			`DELETE FROM tickets WHERE tenant_id = $1`,
			`DELETE FROM currencies WHERE tenant_id = $1`,
			`DELETE FROM registers WHERE tenant_id = $1`,
			`DELETE FROM users WHERE tenant_id = $1`,
			`DELETE FROM employees WHERE tenant_id = $1`,
			`DELETE FROM products WHERE tenant_id = $1`,
			`DELETE FROM companies WHERE tenant_id = $1`,
			`DELETE FROM tenants WHERE id = $1`,
		} {
			_, _ = pool.Exec(bg, q, f.tenant)
		}
	})
	mustExec(t, ctx, pool, `INSERT INTO tenants (id, name) VALUES ($1, 'integrity test')`, f.tenant)
	for i, company := range []string{f.companyA, f.companyB} {
		mustExec(t, ctx, pool, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'integrity test', 'USD')`, company, f.tenant)
		product := []string{f.productA, f.productB}[i]
		mustExec(t, ctx, pool, `INSERT INTO products (id, tenant_id, company_id, name, price, sku) VALUES ($1, $2, $3, 'Integrity product', 1, $1)`,
			product, f.tenant, company)
		ticket := []string{f.ticketA, f.ticketB}[i]
		mustExec(t, ctx, pool, `INSERT INTO tickets (id, tenant_id, company_id, ticket_number, subject) VALUES ($1, $2, $3, $1, 'Integrity ticket')`,
			ticket, f.tenant, company)
	}
	mustExec(t, ctx, pool, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name) VALUES ($1, $2, $3, 'Integrity', 'Employee')`,
		f.employeeB, f.tenant, f.companyB)
	return f
}

func mustExec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// refusedBy asserts that err is the SQLSTATE code raised by constraint.
func refusedBy(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Fatalf("got %v, want %s from %s", err, code, constraint)
	}
}

func integrityContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// T4: a kitchen ticket item names a product of the ticket's own company.
func TestCompanyIntegrity_KitchenTicketItemsKeepTheirCompany(t *testing.T) {
	ctx := integrityContext(t)
	f := newIntegrityFixture(t, ctx)
	ticket := uuid.NewString()
	mustExec(t, ctx, f.pool, `INSERT INTO pos_kitchen_tickets (id, tenant_id, company_id, ticket_number) VALUES ($1, $2, $3, 'K-1')`,
		ticket, f.tenant, f.companyA)
	mustExec(t, ctx, f.pool, `INSERT INTO pos_kitchen_ticket_items (tenant_id, company_id, ticket_id, product_id, product_name) VALUES ($1, $2, $3, $4, 'own')`,
		f.tenant, f.companyA, ticket, f.productA)
	_, err := f.pool.Exec(ctx, `INSERT INTO pos_kitchen_ticket_items (tenant_id, company_id, ticket_id, product_id, product_name) VALUES ($1, $2, $3, $4, 'foreign')`,
		f.tenant, f.companyA, ticket, f.productB)
	refusedBy(t, err, "23503", "pos_kitchen_ticket_items_product_scope_fkey")
}

// T10: certifications and ticket duplicates stay in their company.
func TestCompanyIntegrity_ChildRowsKeepTheirCompany(t *testing.T) {
	ctx := integrityContext(t)
	f := newIntegrityFixture(t, ctx)
	_, err := f.pool.Exec(ctx, `INSERT INTO employee_certifications (tenant_id, company_id, employee_id, certification_slug, title) VALUES ($1, $2, $3, 'first-aid', 'First aid')`,
		f.tenant, f.companyA, f.employeeB)
	refusedBy(t, err, "23503", "employee_certifications_employee_scope_fkey")

	_, err = f.pool.Exec(ctx, `UPDATE tickets SET duplicate_of = $1 WHERE id = $2`, f.ticketB, f.ticketA)
	refusedBy(t, err, "23503", "tickets_duplicate_of_scope_fkey")
}

// T6: each company keeps its own currencies.
func TestCompanyIntegrity_CurrencyCodeIsUniquePerCompany(t *testing.T) {
	ctx := integrityContext(t)
	f := newIntegrityFixture(t, ctx)
	insert := `INSERT INTO currencies (id, tenant_id, company_id, code, name) VALUES ($1, $2, $3, 'EUR', 'Euro')`
	mustExec(t, ctx, f.pool, insert, uuid.NewString(), f.tenant, f.companyA)
	mustExec(t, ctx, f.pool, insert, uuid.NewString(), f.tenant, f.companyB)
	_, err := f.pool.Exec(ctx, insert, uuid.NewString(), f.tenant, f.companyA)
	refusedBy(t, err, "23505", "ux_currencies_company_code")
}

// T7: an email stays unique among live accounts of every tenant, and a
// deleted account gives its email back.
func TestCompanyIntegrity_DeletedUserReleasesItsEmail(t *testing.T) {
	ctx := integrityContext(t)
	f := newIntegrityFixture(t, ctx)
	email := "integrity-" + uuid.NewString() + "@example.test"
	insert := `INSERT INTO users (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, 'x', 'active')`
	first := uuid.NewString()
	mustExec(t, ctx, f.pool, insert, first, f.tenant, email)
	_, err := f.pool.Exec(ctx, insert, uuid.NewString(), f.tenant, email)
	refusedBy(t, err, "23505", "users_email_key")

	mustExec(t, ctx, f.pool, `UPDATE users SET deleted_at = now() WHERE id = $1`, first)
	mustExec(t, ctx, f.pool, insert, uuid.NewString(), f.tenant, email)
}

// T8: a live register number is unique in its company; a retired register's
// number does not block a new one.
func TestCompanyIntegrity_RegisterNumbersAreUniquePerCompany(t *testing.T) {
	ctx := integrityContext(t)
	f := newIntegrityFixture(t, ctx)
	insert := `INSERT INTO registers (id, tenant_id, company_id, name, register_number) VALUES ($1, $2, $3, 'Till', $4)`
	retired := uuid.NewString()
	mustExec(t, ctx, f.pool, insert, retired, f.tenant, f.companyA, "REG-01")
	mustExec(t, ctx, f.pool, insert, uuid.NewString(), f.tenant, f.companyB, "REG-01")
	_, err := f.pool.Exec(ctx, insert, uuid.NewString(), f.tenant, f.companyA, " reg-01 ")
	refusedBy(t, err, "23505", "ux_registers_company_register_number")

	mustExec(t, ctx, f.pool, `UPDATE registers SET deleted_at = now() WHERE id = $1`, retired)
	mustExec(t, ctx, f.pool, insert, uuid.NewString(), f.tenant, f.companyA, "REG-01")
}

// T9: a deleted employee's badge can be given to a re-hire.
func TestCompanyIntegrity_DeletedEmployeeReleasesItsBadge(t *testing.T) {
	ctx := integrityContext(t)
	f := newIntegrityFixture(t, ctx)
	insert := `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, badge_id) VALUES ($1, $2, $3, 'Badge', 'Holder', 'B-7')`
	leaver := uuid.NewString()
	mustExec(t, ctx, f.pool, insert, leaver, f.tenant, f.companyB)
	_, err := f.pool.Exec(ctx, insert, uuid.NewString(), f.tenant, f.companyB)
	refusedBy(t, err, "23505", "idx_employees_badge_id_company_active")

	mustExec(t, ctx, f.pool, `UPDATE employees SET deleted_at = now() WHERE id = $1`, leaver)
	mustExec(t, ctx, f.pool, insert, uuid.NewString(), f.tenant, f.companyB)
}

// T11: a company-scoped business row always has a company.
func TestCompanyIntegrity_ScopedRowsNeedACompany(t *testing.T) {
	ctx := integrityContext(t)
	f := newIntegrityFixture(t, ctx)
	_, err := f.pool.Exec(ctx, `INSERT INTO tickets (tenant_id, company_id, ticket_number, subject) VALUES ($1, NULL, $2, 'No company')`,
		f.tenant, uuid.NewString())
	refusedBy(t, err, "23514", "tickets_company_required_chk")
}

// T14: the migration backup tables are closed to the runtime role (RLS is
// forced and the policy matches nothing), though they keep their rows.
func TestCompanyIntegrity_BackupTablesAreClosedToTheRuntimeRole(t *testing.T) {
	ctx := integrityContext(t)
	admin := testutil.OpenIntegrationPool(t, ctx)
	runtime := testutil.OpenIntegrationRLSPool(t, ctx)
	product := "integrity-backup-" + uuid.NewString()
	mustExec(t, ctx, admin, `INSERT INTO noor_product_thumbnail_backups (product_id, company_id, images, thumbnail_url) VALUES ($1, 'c', '{}', 'u')`, product)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM noor_product_thumbnail_backups WHERE product_id = $1`, product)
	})

	var seen int
	if err := runtime.QueryRow(ctx, `SELECT count(*) FROM noor_product_thumbnail_backups`).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != 0 {
		t.Fatalf("the runtime role read %d backup rows", seen)
	}
	_, err := runtime.Exec(ctx, `INSERT INTO noor_product_thumbnail_backups (product_id, company_id, images, thumbnail_url) VALUES ($1, 'c', '{}', 'u')`, uuid.NewString())
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("runtime insert = %v, want a row-level security refusal", err)
	}

	for _, table := range []string{
		"migration_000093_coupon_discount_type_backup", "migration_000094_promotion_rows_backup",
		"migration_000094_promotion_schema_state", "migration_000096_invoice_metadata_state",
		"migration_000097_pricing_graph_backup", "noor_product_thumbnail_backups",
	} {
		var forced bool
		var policies int
		if err := admin.QueryRow(ctx, `
			SELECT c.relforcerowsecurity,
			       (SELECT count(*) FROM pg_policy p WHERE p.polrelid = c.oid AND p.polname = 'no_runtime_access')
			FROM pg_class c WHERE c.oid = to_regclass($1)`, table).Scan(&forced, &policies); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if !forced || policies != 1 {
			t.Fatalf("%s: forced RLS %v, no_runtime_access policies %d", table, forced, policies)
		}
	}
}
