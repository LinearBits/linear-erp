//go:build integration

package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Points go only to a customer of the company: the database refused any
// other while it held the key, and refguard does where the suite schemas
// dropped it (the customer lives in another suite).
func TestAwardPointsNeedsACustomerOfTheCompany(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, pool)
	refguard.Default().Bind(pool)
	t.Cleanup(func() { refguard.Default().Bind(nil) })
	customerID, missing := uuid.NewString(), uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Loyalty Key Customer')`,
		customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM loyalty_ledgers WHERE customer_id = ANY ($1)`, []string{customerID, missing})
		_, _ = pool.Exec(bg, `DELETE FROM loyalty_accounts WHERE customer_id = ANY ($1)`, []string{customerID, missing})
		_, _ = pool.Exec(bg, `DELETE FROM customers WHERE id = $1`, customerID)
	})

	txManager := postgres.NewTxManager(pool)
	repo := loyaltyrepo.NewPostgresRepository(pool, accountsport.New(pool))
	svc := loyaltysvc.NewService(depstest.Complete(pluginkit.ServiceDeps{TxMgr: txManager}), repo)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	t.Run("first award waits for a concurrent void", func(t *testing.T) {
		saleID := uuid.NewString()
		err := txManager.WithTx(scoped, func(txCtx context.Context, _ db.Tx) error {
			if err := svc.ReverseSale(txCtx, tenantID, customerID, saleID); err != nil {
				return err
			}
			waitCtx, cancel := context.WithTimeout(scoped, 250*time.Millisecond)
			defer cancel()
			err := svc.AwardPoints(waitCtx, tenantID, customerID, 50, "SALE", saleID)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("award during the uncommitted void returned %v, want deadline exceeded", err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.AwardPoints(scoped, tenantID, customerID, 50, "SALE", saleID); err != nil {
			t.Fatal(err)
		}
		if account, err := repo.GetAccount(scoped, tenantID, companyID, customerID); err != nil || account != nil {
			t.Fatalf("voided sale opened a points account: %+v, %v", account, err)
		}
	})
	if err := svc.AwardPoints(scoped, tenantID, customerID, 50, "MANUAL", "key-ok"); err != nil {
		t.Fatalf("award to a customer of the company: %v", err)
	}
	t.Run("checkout preview respects suspended accounts", func(t *testing.T) {
		programID := uuid.NewString()
		if _, err := pool.Exec(ctx, `
			INSERT INTO loyalty_programs (id, tenant_id, company_id, name, status, points_per_unit, redemption_rate)
			VALUES ($1, $2, $3, 'Eligibility Test', 'active', 2, 0.01)
		`, programID, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM loyalty_programs WHERE id = $1`, programID)
		})
		domain := loyaltysvc.NewDomain(depstest.Complete(pluginkit.ServiceDeps{DB: pool}))
		active, err := domain.QuoteEarn(scoped, tenantID, companyID, customerID, 20, "pos")
		if err != nil || active.Points <= 0 || active.Balance != 50 {
			t.Fatalf("active account quote = %+v, %v", active, err)
		}
		if _, err := pool.Exec(ctx, `UPDATE loyalty_accounts SET status = 'suspended' WHERE customer_id = $1`, customerID); err != nil {
			t.Fatal(err)
		}
		suspended, err := domain.QuoteEarn(scoped, tenantID, companyID, customerID, 20, "pos")
		if err != nil || suspended.Points != 0 || suspended.Balance != 50 {
			t.Fatalf("suspended account quote = %+v, %v", suspended, err)
		}
	})
	if err := svc.AwardPoints(scoped, tenantID, missing, 500, "MANUAL", "key-missing"); err == nil {
		t.Fatal("points were awarded to a customer that does not exist")
	}
	var accounts int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM loyalty_accounts WHERE customer_id = $1`, missing).Scan(&accounts); err != nil || accounts != 0 {
		t.Fatalf("accounts for the missing customer = %d, %v", accounts, err)
	}
}
