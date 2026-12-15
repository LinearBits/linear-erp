//go:build integration

package repository_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestRedeemPointsPostgres: concurrent redemptions under one reference deduct
// once, the same reference with other points is a conflict, a redemption needs
// a reference, and the customer's points copy follows the account.
func TestRedeemPointsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, pool)
	customerID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Loyalty Redeem Customer')`,
		customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM loyalty_ledgers WHERE customer_id = $1`, customerID)
		_, _ = pool.Exec(bg, `DELETE FROM loyalty_accounts WHERE customer_id = $1`, customerID)
		_, _ = pool.Exec(bg, `DELETE FROM customers WHERE id = $1`, customerID)
	})

	svc := loyaltysvc.NewService(depstest.Complete(pluginkit.ServiceDeps{TxMgr: postgres.NewTxManager(pool)}), loyaltyrepo.NewPostgresRepository(pool, accountsport.New(pool)))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	if err := svc.AwardPoints(scoped, tenantID, customerID, 100, "SALE", "sale-earn"); err != nil {
		t.Fatalf("award: %v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = svc.RedeemPoints(scoped, tenantID, customerID, 30, "sale", "sale-pay")
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("redeem %d: %v", i, err)
		}
	}
	if err := svc.RedeemPoints(scoped, tenantID, customerID, 40, "sale", "sale-pay"); !apperr.IsConflict(err) {
		t.Fatalf("same reference, other points = %v, want conflict", err)
	}
	if err := svc.RedeemPoints(scoped, tenantID, customerID, 5, "", ""); err == nil {
		t.Fatal("a redemption without a reference succeeded")
	}

	var points, redeemed float64
	var rows int
	if err := pool.QueryRow(ctx, `SELECT loyalty_points::float8, total_points_redeemed::float8,
		(SELECT count(*) FROM loyalty_ledgers WHERE customer_id = $1 AND transaction_type = 'REDEEM')
		FROM customers WHERE id = $1`, customerID).Scan(&points, &redeemed, &rows); err != nil {
		t.Fatal(err)
	}
	if points != 70 || redeemed != 30 || rows != 1 {
		t.Fatalf("customer points %v, redeemed %v, REDEEM rows %d; want 70, 30, 1", points, redeemed, rows)
	}
}
