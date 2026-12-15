//go:build integration

package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A subscription whose renewal finance refuses does not hold back the
// others: each catches up in its own transaction, and the run reports the
// one that failed.
func TestRenewalFailureDoesNotStopOtherSubscriptions_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "company-"+uuid.NewString()
	refused, billed := "customer-"+uuid.NewString(), "customer-"+uuid.NewString()
	subRefused, subBilled := "subscription-"+uuid.NewString(), "subscription-"+uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM invoices WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(cleanup, `DELETE FROM customer_subscriptions WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(cleanup, `DELETE FROM customers WHERE tenant_id = $1::uuid`, tenantID)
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
	exec(`INSERT INTO companies (id, tenant_id, name, currency, timezone) VALUES ($1, $2, 'Renewal company', 'USD', 'UTC')`, companyID, tenantID)
	for sub, customer := range map[string]string{subRefused: refused, subBilled: billed} {
		exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Renewal customer')`, customer, tenantID, companyID)
		exec(`INSERT INTO customer_subscriptions (id, tenant_id, company_id, status, billing_cycle, amount, currency, customer_id, next_billing_date)
			VALUES ($1, $2, $3, 'active', 'monthly', 10, 'USD', $4, '2026-08-04')`, sub, tenantID, companyID, customer)
	}
	creator := renewalInvoiceFunc(func(ctx context.Context, data map[string]any) (map[string]any, error) {
		if data["customer_id"] == refused {
			return nil, errors.New("this invoice needs a supervisor")
		}
		sc := tenant.FromContext(ctx)
		id := uuid.NewString()
		_, err := db.TxFromContext(ctx).Exec(ctx, `INSERT INTO invoices (id, tenant_id, company_id, customer_id, subscription_id,
			invoice_type, invoice_number, status, total, amount_paid, balance_due)
			VALUES ($1, $2, $3, $4, $5, 'sales', $1, 'sent', 10, 0, 10)`, id, sc.TenantID, sc.CompanyID, data["customer_id"], data["subscription_id"])
		return map[string]any{"id": id}, err
	})
	job := NewRenewalJob(pool, postgres.NewTxManager(pool), func() InvoiceCreator { return creator },
		func(_ context.Context, id, _ string) bool { return id == tenantID })
	job.now = func() time.Time { return time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC) }
	if err := job.RunDaily(ctx); err == nil || !strings.Contains(err.Error(), "1 subscription renewal(s) failed") {
		t.Fatalf("run: %v, want the one refused renewal reported", err)
	}
	for sub, want := range map[string]struct {
		next     string
		invoices int
	}{subRefused: {"2026-08-04", 0}, subBilled: {"2026-11-04", 3}} {
		var next string
		var invoices int
		if err := pool.QueryRow(ctx, `SELECT next_billing_date::text, (SELECT count(*) FROM invoices i WHERE i.subscription_id = s.id)
			FROM customer_subscriptions s WHERE s.id = $1`, sub).Scan(&next, &invoices); err != nil {
			t.Fatal(err)
		}
		if next != want.next || invoices != want.invoices {
			t.Errorf("%s: next %s with %d invoices, want %s with %d", sub, next, invoices, want.next, want.invoices)
		}
	}
}
