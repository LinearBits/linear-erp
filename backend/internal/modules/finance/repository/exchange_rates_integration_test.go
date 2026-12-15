//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestExchangeRatesAndBaseCurrency(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co, co2 := uuid.NewString(), "co-"+uuid.NewString(), "co-"+uuid.NewString()
	for _, q := range []string{
		`INSERT INTO tenants (id, name) VALUES ('` + tn + `'::uuid, 'FX Tenant')`,
		`INSERT INTO companies (id, tenant_id, name, currency, settings) VALUES ('` + co + `', '` + tn + `'::uuid, 'FX Co', 'EGP', '{"currency":"USD"}')`,
		`INSERT INTO companies (id, tenant_id, name, currency) VALUES ('` + co2 + `', '` + tn + `'::uuid, 'Plain Co', 'GBP')`,
		`INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date) VALUES
			('r1', '` + tn + `'::uuid, '` + co + `', 'USD', 'EGP', 48, '2026-08-01'),
			('r2', '` + tn + `'::uuid, '` + co + `', 'EGP', 'USD', 0.02, '2026-08-15'),
			('r3', '` + tn + `'::uuid, '` + co + `', 'USD', 'EGP', 55, '2026-09-10')`,
	} {
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	repo := NewRepository(pool)
	if base, err := repo.CompanyBaseCurrency(ctx, tn, co); err != nil || base != "EGP" {
		t.Fatalf("companies.currency is the base, a settings key is ignored: %q %v", base, err)
	}
	if base, err := repo.CompanyBaseCurrency(ctx, tn, co2); err != nil || base != "GBP" {
		t.Fatalf("company currency: %q %v", base, err)
	}
	if _, err := repo.CompanyBaseCurrency(ctx, tn, "co-missing"); !apperr.IsNotFound(err) {
		t.Fatalf("missing company = %v, want not found", err)
	}
	rate, eff, found, err := repo.LatestExchangeRate(ctx, tn, co, "USD", "EGP", time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || !found || rate != 50 || eff.Format("2006-01-02") != "2026-08-15" {
		t.Fatalf("rate=%v eff=%v found=%v err=%v", rate, eff, found, err)
	}
	if _, _, found, _ := repo.LatestExchangeRate(ctx, tn, co, "USD", "EGP", time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC)); found {
		t.Fatal("no rate before the first effective date")
	}

	var cur string
	// A payment inserted without a currency takes the company base currency.
	if _, err := tx.Exec(ctx, `INSERT INTO payments (id, tenant_id, company_id, direction) VALUES ('p-db', $1::uuid, $2, 'in')`, tn, co); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT currency FROM payments WHERE id = 'p-db'`).Scan(&cur); err != nil || cur != "EGP" {
		t.Fatalf("db default currency = %q %v", cur, err)
	}
}
