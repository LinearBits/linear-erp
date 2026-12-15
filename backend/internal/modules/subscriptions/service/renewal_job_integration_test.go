//go:build integration

package service

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type recordingRenewalInvoiceCreator struct{ calls int }

func (r *recordingRenewalInvoiceCreator) Create(context.Context, map[string]any) (map[string]any, error) {
	r.calls++
	return map[string]any{"id": "unexpected-invoice"}, nil
}

type renewalInvoiceFunc func(context.Context, map[string]any) (map[string]any, error)

func (f renewalInvoiceFunc) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	return f(ctx, data)
}

func TestRenewalPersistsBillingDayAcrossShortMonths_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)
	tenantID, companyID := uuid.NewString(), "company-"+uuid.NewString()
	customerID, subscriptionID := "customer-"+uuid.NewString(), "subscription-"+uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1, 'Renewal test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency, timezone)
		VALUES ($1, $2, 'Renewal company', 'USD', 'UTC')`, companyID, tenantID)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Renewal customer')`, customerID, tenantID, companyID)
	exec(`INSERT INTO customer_subscriptions (id, tenant_id, company_id, status, billing_cycle, amount, currency, customer_id, next_billing_date)
		VALUES ($1, $2, $3, 'active', 'monthly', 10, 'USD', $4, '2026-01-30')`, subscriptionID, tenantID, companyID, customerID)
	creator := renewalInvoiceFunc(func(ctx context.Context, data map[string]any) (map[string]any, error) {
		sc := tenant.FromContext(ctx)
		id := uuid.NewString()
		_, err := db.TxFromContext(ctx).Exec(ctx, `INSERT INTO invoices (id, tenant_id, company_id, customer_id, subscription_id,
			invoice_type, invoice_number, status, total, amount_paid, balance_due)
			VALUES ($1, $2, $3, $4, $5, 'sales', $1, 'sent', 10, 0, 10)`, id, sc.TenantID, sc.CompanyID, data["customer_id"], data["subscription_id"])
		return map[string]any{"id": id}, err
	})
	for _, tt := range []struct{ run, next string }{{"2026-01-30", "2026-02-28"}, {"2026-02-28", "2026-03-30"}} {
		job := NewRenewalJob(pool, postgres.NewTxManager(pool), func() InvoiceCreator { return creator }, nil)
		if count, err := job.ProcessSubscription(ctx, subscriptionID, tenantID, companyID, day(tt.run)); count != 1 || err != nil {
			t.Fatalf("renewal on %s returned %d, %v", tt.run, count, err)
		}
		var next, anchor string
		if err := tx.QueryRow(ctx, `SELECT next_billing_date::text, billing_anchor::text FROM customer_subscriptions WHERE id = $1`, subscriptionID).Scan(&next, &anchor); err != nil {
			t.Fatal(err)
		}
		if next != tt.next || anchor != "2026-01-30" {
			t.Fatalf("renewal on %s saved next date %s and anchor %s", tt.run, next, anchor)
		}
	}
}

func TestRenewalRejectsNonFiniteStoredAmount_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "company-"+uuid.NewString()
	customerID, subscriptionID := "customer-"+uuid.NewString(), "subscription-"+uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM customer_subscriptions WHERE id = $1`, subscriptionID)
		_, _ = pool.Exec(cleanup, `DELETE FROM customers WHERE id = $1`, customerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Renewal test')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency, timezone)
		VALUES ($1, $2, 'Renewal company', 'USD', 'UTC')`, companyID, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name)
		VALUES ($1, $2, $3, 'Renewal customer')`, customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO customer_subscriptions
		(id, tenant_id, company_id, status, billing_cycle, amount, currency, customer_id, next_billing_date)
		VALUES ($1, $2, $3, 'active', 'monthly', 'NaN'::numeric, 'USD', $4, '2026-10-04')`,
		subscriptionID, tenantID, companyID, customerID); err != nil {
		t.Fatal(err)
	}
	creator := &recordingRenewalInvoiceCreator{}
	job := NewRenewalJob(pool, postgres.NewTxManager(pool), func() InvoiceCreator { return creator }, nil)
	issued, err := job.ProcessSubscription(ctx, subscriptionID, tenantID, companyID, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	if err == nil || !strings.Contains(err.Error(), "amount") || issued != 0 || creator.calls != 0 {
		t.Fatalf("renewal: issued=%d invoice calls=%d err=%v; want amount error before invoicing", issued, creator.calls, err)
	}
}

func TestRenewalSkipsInactiveCompanyAndTenant_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "company-"+uuid.NewString()
	customerID, subscriptionID := "customer-"+uuid.NewString(), "subscription-"+uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM customer_subscriptions WHERE id = $1`, subscriptionID)
		_, _ = pool.Exec(cleanup, `DELETE FROM customers WHERE id = $1`, customerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1, 'Renewal test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency, timezone, is_active)
		VALUES ($1, $2, 'Renewal company', 'USD', 'UTC', false)`, companyID, tenantID)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name)
		VALUES ($1, $2, $3, 'Renewal customer')`, customerID, tenantID, companyID)
	exec(`INSERT INTO customer_subscriptions
		(id, tenant_id, company_id, status, billing_cycle, amount, currency, customer_id, next_billing_date)
		VALUES ($1, $2, $3, 'active', 'monthly', 10, 'USD', $4, '2026-10-04')`, subscriptionID, tenantID, companyID, customerID)
	creator := &recordingRenewalInvoiceCreator{}
	job := NewRenewalJob(pool, postgres.NewTxManager(pool), func() InvoiceCreator { return creator },
		func(_ context.Context, id, _ string) bool { return id == tenantID })
	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	job.now = func() time.Time { return now }
	if err := job.RunDaily(ctx); err != nil || creator.calls != 0 {
		t.Errorf("daily renewal attempted %d invoices for an inactive company: %v", creator.calls, err)
	}
	exec(`UPDATE companies SET is_active = true WHERE id = $1`, companyID)
	exec(`UPDATE tenants SET is_active = false WHERE id = $1`, tenantID)
	exec(`UPDATE customer_subscriptions SET next_billing_date = '2026-10-04' WHERE id = $1`, subscriptionID)
	before := creator.calls
	if count, err := job.ProcessSubscription(ctx, subscriptionID, tenantID, companyID, now); err != nil || count != 0 || creator.calls != before {
		t.Errorf("locked renewal attempted %d invoices for an inactive tenant: count=%d err=%v", creator.calls-before, count, err)
	}
}

func TestRenewalOverdueUsesCompanyCalendar_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "company-"+uuid.NewString()
	customerID, subscriptionID, invoiceID := "customer-"+uuid.NewString(), "subscription-"+uuid.NewString(), "invoice-"+uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM invoices WHERE id = $1`, invoiceID)
		_, _ = pool.Exec(cleanup, `DELETE FROM customer_subscriptions WHERE id = $1`, subscriptionID)
		_, _ = pool.Exec(cleanup, `DELETE FROM customers WHERE id = $1`, customerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1, 'Renewal test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency, timezone)
		VALUES ($1, $2, 'Renewal company', 'USD', 'Africa/Cairo')`, companyID, tenantID)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name)
		VALUES ($1, $2, $3, 'Renewal customer')`, customerID, tenantID, companyID)
	exec(`INSERT INTO customer_subscriptions
		(id, tenant_id, company_id, status, billing_cycle, amount, currency, customer_id, next_billing_date)
		VALUES ($1, $2, $3, 'active', 'monthly', 10, 'USD', $4, '2026-11-01')`,
		subscriptionID, tenantID, companyID, customerID)
	exec(`INSERT INTO invoices
		(id, tenant_id, company_id, customer_id, subscription_id, invoice_type, invoice_number, status, total, amount_paid, balance_due, due_at)
		VALUES ($1, $2, $3, $4, $5, 'sales', $6, 'sent', 10, 0, 10, '2026-09-27T22:00:00Z')`,
		invoiceID, tenantID, companyID, customerID, subscriptionID, "INV-"+uuid.NewString())

	// Finance owns the invoices and reads their due days (its SQL is tested
	// there); the job asks it with the oldest due day still in grace and the
	// company's timezone.
	finance := &dueInvoices{due: time.Date(2026, 9, 27, 22, 0, 0, 0, time.UTC), open: true}
	job := NewRenewalJob(pool, postgres.NewTxManager(pool), nil, nil).WithInvoiceReads(finance.resolve)
	check := func(now time.Time, wantStatus string) {
		t.Helper()
		issued, err := job.ProcessSubscription(ctx, subscriptionID, tenantID, companyID, now)
		if err != nil || issued != 0 {
			t.Fatalf("renewal at %s: issued=%d err=%v", now, issued, err)
		}
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM customer_subscriptions WHERE id = $1`, subscriptionID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != wantStatus {
			t.Fatalf("renewal at %s: status=%s, want %s", now, status, wantStatus)
		}
	}
	check(time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC), "active")
	check(time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC), "overdue")

	// A renewal invoice is due on a calendar date this job writes as a UTC
	// midnight. West of UTC that instant is the evening before: with no grace
	// it must still not be overdue on its own due day.
	exec(`UPDATE customer_subscriptions SET status = 'active' WHERE id = $1`, subscriptionID)
	exec(`UPDATE companies SET timezone = 'America/New_York', settings = '{"subscription_grace_days": "0"}' WHERE id = $1`, companyID)
	exec(`UPDATE invoices SET due_at = '2026-10-10T00:00:00Z' WHERE id = $1`, invoiceID)
	finance.due = time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	check(time.Date(2026, 10, 10, 16, 0, 0, 0, time.UTC), "active")
	check(time.Date(2026, 10, 11, 16, 0, 0, 0, time.UTC), "overdue")
	// Cairo's default grace and then no grace in New York.
	wantCutoffs := []string{"2026-09-28", "2026-09-29", "2026-10-10", "2026-10-11"}
	wantZones := []string{"Africa/Cairo", "Africa/Cairo", "America/New_York", "America/New_York"}
	if !reflect.DeepEqual(finance.cutoffs, wantCutoffs) || !reflect.DeepEqual(finance.timezones, wantZones) {
		t.Fatalf("finance asked cutoffs %v in %v, want %v in %v", finance.cutoffs, finance.timezones, wantCutoffs, wantZones)
	}
}
