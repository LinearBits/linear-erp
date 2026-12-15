//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestTakeBackPointsPostgres: points awarded by mistake leave the balance and
// the lifetime earnings (the tier basis) as one VOID row; a retry moves
// nothing, the same reference cannot take a different number, and no more
// than the balance can be taken.
func TestTakeBackPointsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, pool)
	customerID, accountID := uuid.NewString(), uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Loyalty Take Back Customer')`,
		customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM loyalty_ledgers WHERE customer_id = $1`, customerID)
		_, _ = pool.Exec(bg, `DELETE FROM loyalty_accounts WHERE customer_id = $1`, customerID)
		_, _ = pool.Exec(bg, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	repo := loyaltyrepo.NewPostgresRepository(pool, accountsport.New(pool))
	now := time.Now().UTC()
	if _, _, err := repo.CreateAccount(ctx, &types.LoyaltyAccount{
		BaseModel:  store.BaseModel{ID: accountID, TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
		CustomerID: customerID, TotalPoints: 100, TotalEarned: 100, Tier: "Standard",
	}); err != nil {
		t.Fatal(err)
	}
	svc := loyaltysvc.NewService(depstest.Complete(pluginkit.ServiceDeps{TxMgr: postgres.NewTxManager(pool)}), repo)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	figures := func() (points, earned float64) {
		acc, err := repo.GetAccount(ctx, tenantID, companyID, customerID)
		if err != nil || acc == nil {
			t.Fatalf("GetAccount: %v %v", acc, err)
		}
		var mirror float64
		if err := pool.QueryRow(ctx, `SELECT loyalty_points::float8 FROM customers WHERE id = $1`, customerID).Scan(&mirror); err != nil {
			t.Fatal(err)
		}
		if mirror != acc.TotalPoints {
			t.Fatalf("customer shows %v points, account %v", mirror, acc.TotalPoints)
		}
		return acc.TotalPoints, acc.TotalEarned
	}

	for i := 0; i < 2; i++ { // the second is a retry
		if err := svc.TakeBackPoints(scoped, tenantID, customerID, 30, "MANUAL", "TKT-1#a"); err != nil {
			t.Fatalf("take back (try %d): %v", i+1, err)
		}
		if points, earned := figures(); points != 70 || earned != 70 {
			t.Fatalf("after try %d: %v points, %v earned; want 70, 70", i+1, points, earned)
		}
	}
	if err := svc.TakeBackPoints(scoped, tenantID, customerID, 10, "MANUAL", "TKT-1#a"); !apperr.IsConflict(err) {
		t.Fatalf("same reference, other points: %v, want conflict", err)
	}
	if err := svc.TakeBackPoints(scoped, tenantID, customerID, 71, "MANUAL", "TKT-2#b"); !apperr.IsBadRequest(err) {
		t.Fatalf("more than the balance: %v, want refused", err)
	}
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM loyalty_ledgers WHERE customer_id = $1 AND transaction_type = 'VOID' AND points = -30`, customerID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("VOID rows = %d (%v), want 1", rows, err)
	}
}
