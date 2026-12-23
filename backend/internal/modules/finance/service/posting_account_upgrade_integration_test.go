//go:build integration

package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"
)

// The upgrade gives every company the accounts of the new posting symbols. An
// account of the company's own that happens to have the standard code is not
// taken for one of them, whatever its type: the company picks it in Settings.
func TestUpgradeMapsOnlyItsOwnPostingAccounts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	company := func(own map[string]string) string {
		t.Helper()
		tenantID, companyID := uuid.NewString(), uuid.NewString()
		exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Upgrade')`, tenantID)
		exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Upgrade', 'USD')`, companyID, tenantID)
		account := func(code, name, kind string) string {
			id := uuid.NewString()
			exec(`INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type) VALUES ($1, $2::uuid, $3, $4, $5, $6)`,
				id, tenantID, companyID, code, name, kind)
			return id
		}
		for symbol, id := range map[string]string{
			"sales_tax_payable": account("2200", "Sales Tax Payable", "liability"),
			"payroll_payable":   account("2110", "Payroll Payable", "liability"),
			"inventory":         account("1200", "Inventory", "asset"),
		} {
			exec(`INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id) VALUES ($1::uuid, $2, $3, $4)`, tenantID, companyID, symbol, id)
		}
		for code, name := range own {
			account(code, name, map[string]string{"1150": "asset", "1230": "asset", "2210": "liability", "1260": "asset", "2220": "liability", "1180": "asset", "2180": "liability"}[code])
		}
		return companyID
	}
	plain := company(nil)
	custom := company(map[string]string{"1150": "Undeposited cheques", "2210": "Customs duty payable", "1230": "Goods on consignment", "1260": "Deposits paid", "2220": "Rates payable", "1180": "Staff loans", "2180": "Customer deposits"})

	for _, name := range []string{"20261222160100_erp_tax_return_settlement.sql", "20261222190500_erp_employee_loans.sql", "20261223010200_erp_sales_deliveries.sql", "20261223050200_erp_withholding_tax.sql", "20261223190100_erp_intercompany.sql"} {
		migration, err := os.ReadFile(filepath.Join(schemasql.MigrationsDir(), name))
		if err != nil {
			t.Fatal(err)
		}
		backfill := string(migration)[strings.LastIndex(string(migration), "DO $erp$"):]
		exec(backfill)
		exec(backfill)
	}

	mapped := func(companyID, symbol string) (code string) {
		t.Helper()
		if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT a.account_code FROM posting_accounts p JOIN chart_of_accounts a ON a.id = p.account_id
			WHERE p.company_id = $1 AND p.symbol = $2), '')`, companyID, symbol).Scan(&code); err != nil {
			t.Fatal(err)
		}
		return code
	}
	for symbol, code := range map[string]string{
		"tax_settlement": "2210", "employee_advances_receivable": "1150", "goods_delivered_not_invoiced": "1230",
		"withholding_tax_receivable": "1260", "withholding_tax_payable": "2220",
		"intercompany_receivable": "1180", "intercompany_payable": "2180",
	} {
		if got := mapped(plain, symbol); got != code {
			t.Errorf("%s is mapped to %q, want the new account %s", symbol, got, code)
		}
		if got := mapped(custom, symbol); got != "" {
			t.Errorf("%s is mapped to the company's own account %s", symbol, got)
		}
	}
}
