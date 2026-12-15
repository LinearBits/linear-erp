//go:build integration

package accountsport

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCustomerAccountsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Customers Tenant", "Shop")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, otherCompany, "Customers Tenant", "Other Shop")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"customers", "tax_zones", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	customer, gone := uuid.NewString(), uuid.NewString()
	for _, c := range []struct {
		id, email string
		deleted   bool
	}{{customer, "Ana@Example.test", false}, {gone, "gone@example.test", true}} {
		var deletedAt any
		if c.deleted {
			deletedAt = time.Now()
		}
		if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name, email, deleted_at) VALUES ($1, $2, $3, 'C', $4, $5)`,
			c.id, tenantID, companyID, c.email, deletedAt); err != nil {
			t.Fatal(err)
		}
	}
	p := New(pool)

	for _, tc := range []struct {
		company, email string
		want           bool
	}{
		{companyID, "ana@example.test", true},
		{otherCompany, "ana@example.test", false},
		{companyID, "gone@example.test", false},
		{companyID, "new@example.test", false},
	} {
		if taken, err := p.CustomerEmailTaken(ctx, tenantID, tc.company, tc.email); err != nil || taken != tc.want {
			t.Fatalf("CustomerEmailTaken(%s, %s) = %v, %v; want %v", tc.company, tc.email, taken, err, tc.want)
		}
	}

	if err := p.MirrorLoyaltyBalance(ctx, plugincaps.CustomerLoyaltyBalance{
		TenantID: tenantID, CompanyID: companyID, CustomerID: customer, TotalPoints: 70.5, TotalEarned: 100, TotalRedeemed: 29.5,
	}); err != nil {
		t.Fatal(err)
	}
	var points, earned, redeemed float64
	if err := pool.QueryRow(ctx, `SELECT loyalty_points::float8, total_points_earned::float8, total_points_redeemed::float8 FROM customers WHERE id = $1`,
		customer).Scan(&points, &earned, &redeemed); err != nil || points != 70.5 || earned != 100 || redeemed != 29.5 {
		t.Fatalf("mirrored = %v %v %v, %v", points, earned, redeemed, err)
	}
}
