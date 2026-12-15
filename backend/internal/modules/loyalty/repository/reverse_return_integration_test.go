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
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestReverseReturnPostgres runs the return reversal against the real ledger
// SQL: a discount redemption restored and the earn reversed pro rata, a replay
// moving nothing, and a second return capped by what the first moved.
func TestReverseReturnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, pool)
	customerID, saleID, accountID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Loyalty Return Customer')`,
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
		CustomerID: customerID, TotalPoints: 100, Tier: "Standard",
	}); err != nil {
		t.Fatal(err)
	}
	for _, e := range []types.LoyaltyLedger{
		{TransactionType: "EARN", Points: 40, ReferenceType: "SALE", ReferenceID: saleID},
		{TransactionType: "REDEEM", Points: -200, ReferenceType: "sale", ReferenceID: saleID},
	} {
		e.BaseModel = store.BaseModel{ID: uuid.NewString(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now}
		e.AccountID, e.CustomerID = accountID, customerID
		if err := repo.AddLedgerEntry(ctx, &e); err != nil {
			t.Fatal(err)
		}
	}

	svc := loyaltysvc.NewService(depstest.Complete(pluginkit.ServiceDeps{TxMgr: postgres.NewTxManager(pool)}), repo)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	balance := func() float64 {
		acc, err := repo.GetAccount(ctx, tenantID, companyID, customerID)
		if err != nil || acc == nil {
			t.Fatalf("GetAccount: %v %v", acc, err)
		}
		// The customer row carries a copy of the account, written with it.
		var points, earned, redeemed float64
		if err := pool.QueryRow(ctx, `SELECT loyalty_points::float8, total_points_earned::float8, total_points_redeemed::float8 FROM customers WHERE id = $1`,
			customerID).Scan(&points, &earned, &redeemed); err != nil {
			t.Fatal(err)
		}
		if points != acc.TotalPoints || earned != acc.TotalEarned || redeemed != acc.TotalRedeemed {
			t.Fatalf("customer points %v/%v/%v, account %v/%v/%v", points, earned, redeemed, acc.TotalPoints, acc.TotalEarned, acc.TotalRedeemed)
		}
		return acc.TotalPoints
	}

	steps := []struct {
		returnID string
		share    float64
		want     float64
	}{
		{"ret-a", 0.25, 140}, // +50 restored, −10 reversed
		{"ret-a", 0.25, 140}, // replay
		{"ret-b", 0.9, 260},  // capped: +150 restored, −30 reversed
	}
	for _, s := range steps {
		if err := svc.ReverseReturn(scoped, tenantID, customerID, saleID, s.returnID, s.share, true); err != nil {
			t.Fatalf("ReverseReturn(%s): %v", s.returnID, err)
		}
		if got := balance(); got != s.want {
			t.Fatalf("after %s balance = %v, want %v", s.returnID, got, s.want)
		}
	}
	reversed, restored, err := repo.SumSaleReturnPoints(ctx, tenantID, companyID, customerID, saleID)
	if err != nil || reversed != 40 || restored != 200 {
		t.Fatalf("SumSaleReturnPoints = %v, %v, %v; want 40, 200", reversed, restored, err)
	}
}

// TestRestoreReturnPointsPostgres: points a sale redeemed as a tender come back
// as a RETURN_RESTORE row that moves the balance and total_redeemed but never
// total_earned (the tier basis); replays are no-ops and the total is capped by
// what the sale redeemed.
func TestRestoreReturnPointsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, pool)
	customerID, saleID, accountID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Loyalty Restore Customer')`,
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
		CustomerID: customerID, TotalPoints: 50, TotalEarned: 250, TotalRedeemed: 200, Tier: "Standard",
	}); err != nil {
		t.Fatal(err)
	}
	redeem := types.LoyaltyLedger{TransactionType: "REDEEM", Points: -200, ReferenceType: "sale", ReferenceID: saleID}
	redeem.BaseModel = store.BaseModel{ID: uuid.NewString(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now}
	redeem.AccountID, redeem.CustomerID = accountID, customerID
	if err := repo.AddLedgerEntry(ctx, &redeem); err != nil {
		t.Fatal(err)
	}

	svc := loyaltysvc.NewService(depstest.Complete(pluginkit.ServiceDeps{TxMgr: postgres.NewTxManager(pool)}), repo)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	steps := []struct {
		returnID          string
		points, wantGiven float64
		wantBalance       float64
	}{
		{"ret-a", 120, 120, 170},
		{"ret-a", 120, 120, 170}, // replay reports the first restore
		{"ret-b", 150, 80, 250},  // capped at what the sale redeemed
		{"ret-c", 10, 0, 250},
	}
	for _, s := range steps {
		given, err := svc.RestoreReturnPoints(scoped, tenantID, customerID, saleID, s.returnID, s.points)
		if err != nil {
			t.Fatalf("RestoreReturnPoints(%s): %v", s.returnID, err)
		}
		acc, err := repo.GetAccount(ctx, tenantID, companyID, customerID)
		if err != nil || acc == nil {
			t.Fatalf("GetAccount: %v %v", acc, err)
		}
		if given != s.wantGiven || acc.TotalPoints != s.wantBalance || acc.TotalEarned != 250 {
			t.Fatalf("%s: given %v balance %v earned %v; want %v %v 250", s.returnID, given, acc.TotalPoints, acc.TotalEarned, s.wantGiven, s.wantBalance)
		}
	}
	if acc, _ := repo.GetAccount(ctx, tenantID, companyID, customerID); acc.TotalRedeemed != 0 {
		t.Fatalf("total_redeemed = %v, want 0", acc.TotalRedeemed)
	}
	if _, restored, err := repo.SumSaleReturnPoints(ctx, tenantID, companyID, customerID, saleID); err != nil || restored != 200 {
		t.Fatalf("restored = %v, %v; want 200", restored, err)
	}
	var earns int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM loyalty_ledgers WHERE customer_id = $1 AND transaction_type = 'EARN'`, customerID).Scan(&earns); err != nil || earns != 0 {
		t.Fatalf("EARN rows = %d, %v; want 0", earns, err)
	}
}
