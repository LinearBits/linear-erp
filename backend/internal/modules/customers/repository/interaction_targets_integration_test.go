//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCustomerInteractionTargetsOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	fixture := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatalf("insert interaction fixture: %v", err)
		}
	}
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	customerID, employeeID, vendorID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	fixture(`INSERT INTO tenants (id, name) VALUES ($1, 'Interaction fixture')`, tenantID)
	fixture(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $3, 'Company A', 'USD'), ($2, $3, 'Company B', 'USD')`,
		companyID, otherCompany, tenantID)
	fixture(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Customer')`, customerID, tenantID, companyID)
	fixture(`INSERT INTO employees (id, tenant_id, company_id) VALUES ($1, $2, $3)`, employeeID, tenantID, companyID)
	fixture(`INSERT INTO vendors (id, tenant_id, company_id, name, currency) VALUES ($1, $2, $3, 'Supplier', 'USD')`, vendorID, tenantID, companyID)

	insert := func(company, entityType, entityID, channel string) error {
		_, err := tx.Exec(ctx, `INSERT INTO customer_interactions
			(tenant_id, company_id, entity_type, entity_id, channel)
			VALUES ($1,$2,$3,$4,$5)`, tenantID, company, entityType, entityID, channel)
		return err
	}
	for _, valid := range []struct{ company, entityType, entityID, channel string }{
		{companyID, "customer", customerID, "visit"},
		{companyID, "employee", employeeID, "meeting"},
		{companyID, "supplier", vendorID, "support"},
	} {
		if err := insert(valid.company, valid.entityType, valid.entityID, valid.channel); err != nil {
			t.Fatalf("valid %s interaction: %v", valid.entityType, err)
		}
	}

	assertRejected := func(company, entityType, entityID, channel, code string) {
		t.Helper()
		if _, err := tx.Exec(ctx, `SAVEPOINT invalid_interaction`); err != nil {
			t.Fatal(err)
		}
		err := insert(company, entityType, entityID, channel)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code {
			t.Fatalf("%s/%s: expected PostgreSQL error %s, got %v", entityType, entityID, code, err)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT invalid_interaction`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `RELEASE SAVEPOINT invalid_interaction`); err != nil {
			t.Fatal(err)
		}
	}
	// The employee and supplier keys cross suites. Decoupled
	// (ERP_DECOUPLE_SUITE_FKS) they are archived and the entity API enforces
	// them on the written row instead (refguard; see
	// TestWrittenRowsKeepTheirDecoupledKeys), so raw SQL is not refused.
	coupled := func(constraint string) bool {
		t.Helper()
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = $1)`, constraint).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	assertRejected(otherCompany, "customer", customerID, "note", "23503")
	if coupled("customer_interactions_employee_scope_fkey") {
		assertRejected(companyID, "employee", "missing-employee", "note", "23503")
	}
	if coupled("customer_interactions_vendor_scope_fkey") {
		assertRejected(companyID, "supplier", "missing-vendor", "note", "23503")
	}
	assertRejected(companyID, "contact", customerID, "note", "23514")
	assertRejected(companyID, "customer", customerID, "in_person", "23514")
}
