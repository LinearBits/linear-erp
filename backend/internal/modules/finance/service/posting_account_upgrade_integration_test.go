//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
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

	for _, backfill := range []string{
		// Consolidated from 20261222160100_erp_tax_return_settlement.sql
		`DO $erp$
BEGIN
    INSERT INTO chart_of_accounts (
        id, tenant_id, company_id, account_code, account_name, account_type,
        account_subtype, is_system_account, is_active, description
    )
    SELECT gen_random_uuid()::text, p.tenant_id, p.company_id, '2210',
           CASE WHEN l.account_name LIKE '% - %'
                THEN 'ضريبة مستحقة عن الإقرارات المقدمة - Tax Due on Filed Returns'
                ELSE 'Tax Due on Filed Returns' END,
           'liability', 'tax_settlement', true, true, 'Standard liability account'
    FROM posting_accounts p
    JOIN chart_of_accounts l
      ON l.tenant_id = p.tenant_id AND l.company_id = p.company_id AND l.id = p.account_id
    WHERE p.symbol = 'sales_tax_payable'
      AND NOT EXISTS (
          SELECT 1 FROM chart_of_accounts c
          WHERE c.tenant_id = p.tenant_id AND c.company_id = p.company_id
            AND c.account_code = '2210' AND c.deleted_at IS NULL);

    INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id)
    SELECT c.tenant_id, c.company_id, 'tax_settlement', c.id
    FROM chart_of_accounts c
    JOIN posting_accounts p
      ON p.tenant_id = c.tenant_id AND p.company_id = c.company_id AND p.symbol = 'sales_tax_payable'
    WHERE c.account_code = '2210' AND c.deleted_at IS NULL AND c.account_type = 'liability'
      AND c.account_subtype = 'tax_settlement'
    ON CONFLICT (tenant_id, company_id, symbol) DO NOTHING;
END
$erp$;`,
		// Consolidated from 20261222190500_erp_employee_loans.sql
		`DO $erp$
BEGIN
    INSERT INTO chart_of_accounts (
        id, tenant_id, company_id, account_code, account_name, account_type,
        account_subtype, is_system_account, is_active, description
    )
    SELECT gen_random_uuid()::text, p.tenant_id, p.company_id, '1150',
           CASE WHEN l.account_name LIKE '% - %'
                THEN 'سلف وقروض العاملين - Employee Advances & Loans'
                ELSE 'Employee Advances & Loans' END,
           'asset', 'employee_advances', true, true, 'Standard asset account'
    FROM posting_accounts p
    JOIN chart_of_accounts l
      ON l.tenant_id = p.tenant_id AND l.company_id = p.company_id AND l.id = p.account_id
    WHERE p.symbol = 'payroll_payable'
      AND NOT EXISTS (
          SELECT 1 FROM chart_of_accounts c
          WHERE c.tenant_id = p.tenant_id AND c.company_id = p.company_id
            AND c.account_code = '1150' AND c.deleted_at IS NULL);

    INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id)
    SELECT c.tenant_id, c.company_id, 'employee_advances_receivable', c.id
    FROM chart_of_accounts c
    JOIN posting_accounts p
      ON p.tenant_id = c.tenant_id AND p.company_id = c.company_id AND p.symbol = 'payroll_payable'
    WHERE c.account_code = '1150' AND c.deleted_at IS NULL AND c.account_type = 'asset'
      AND c.account_subtype = 'employee_advances'
    ON CONFLICT (tenant_id, company_id, symbol) DO NOTHING;
END
$erp$;`,
		// Consolidated from 20261223010200_erp_sales_deliveries.sql
		`DO $erp$
DECLARE
    added RECORD;
BEGIN
    FOR added IN
        INSERT INTO chart_of_accounts (
            id, tenant_id, company_id, account_code, account_name, account_type,
            account_subtype, is_system_account, is_active, description
        )
        SELECT gen_random_uuid()::text, p.tenant_id, p.company_id, '1230',
               CASE WHEN l.account_name LIKE '% - %'
                    THEN 'بضائع مسلّمة لم تصدر فواتيرها - Goods Delivered Not Invoiced'
                    ELSE 'Goods Delivered Not Invoiced' END,
               'asset', 'goods_delivered_not_invoiced', true, true, 'Standard asset account'
        FROM posting_accounts p
        JOIN chart_of_accounts l
          ON l.tenant_id = p.tenant_id AND l.company_id = p.company_id AND l.id = p.account_id
        WHERE p.symbol = 'inventory'
          AND NOT EXISTS (
              SELECT 1 FROM chart_of_accounts c
              WHERE c.tenant_id = p.tenant_id AND c.company_id = p.company_id
                AND c.account_code = '1230' AND c.deleted_at IS NULL)
        RETURNING id, tenant_id, company_id
    LOOP
        INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id)
        VALUES (added.tenant_id, added.company_id, 'goods_delivered_not_invoiced', added.id)
        ON CONFLICT (tenant_id, company_id, symbol) DO NOTHING;
    END LOOP;
END
$erp$;`,
		// Consolidated from 20261223050200_erp_withholding_tax.sql
		`DO $erp$
BEGIN
    INSERT INTO chart_of_accounts (
        id, tenant_id, company_id, account_code, account_name, account_type,
        account_subtype, is_system_account, is_active, description
    )
    SELECT gen_random_uuid()::text, p.tenant_id, p.company_id, a.code,
           CASE WHEN l.account_name LIKE '% - %' THEN a.name_ar || ' - ' || a.name ELSE a.name END,
           a.kind, a.symbol, true, true, 'Standard ' || a.kind || ' account'
    FROM (VALUES
        ('2220', 'withholding_tax_payable', 'liability', 'Withholding Tax Payable', 'ضريبة الخصم والتحصيل المستحقة'),
        ('1260', 'withholding_tax_receivable', 'asset', 'Withholding Tax Receivable', 'ضرائب خصم وتحصيل مدينة')
    ) AS a (code, symbol, kind, name, name_ar)
    CROSS JOIN posting_accounts p
    JOIN chart_of_accounts l
      ON l.tenant_id = p.tenant_id AND l.company_id = p.company_id AND l.id = p.account_id
    WHERE p.symbol = 'sales_tax_payable'
      AND NOT EXISTS (
          SELECT 1 FROM chart_of_accounts c
          WHERE c.tenant_id = p.tenant_id AND c.company_id = p.company_id
            AND c.account_code = a.code AND c.deleted_at IS NULL);

    INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id)
    SELECT c.tenant_id, c.company_id, c.account_subtype, c.id
    FROM chart_of_accounts c
    JOIN posting_accounts p
      ON p.tenant_id = c.tenant_id AND p.company_id = c.company_id AND p.symbol = 'sales_tax_payable'
    WHERE c.deleted_at IS NULL
      AND (c.account_code, c.account_type, c.account_subtype) IN (
          ('2220', 'liability', 'withholding_tax_payable'),
          ('1260', 'asset', 'withholding_tax_receivable'))
    ON CONFLICT (tenant_id, company_id, symbol) DO NOTHING;
END
$erp$;`,
		// Consolidated from 20261223190100_erp_intercompany.sql
		`DO $erp$
BEGIN
    INSERT INTO chart_of_accounts (
        id, tenant_id, company_id, account_code, account_name, account_type,
        account_subtype, is_system_account, is_active, description
    )
    SELECT gen_random_uuid()::text, p.tenant_id, p.company_id, a.code,
           CASE WHEN l.account_name LIKE '% - %' THEN a.name_ar || ' - ' || a.name ELSE a.name END,
           a.kind, a.symbol, true, true, 'Standard ' || a.kind || ' account'
    FROM (VALUES
        ('1180', 'intercompany_receivable', 'asset', 'Due from Sister Companies', 'مستحق من الشركات الشقيقة'),
        ('2180', 'intercompany_payable', 'liability', 'Due to Sister Companies', 'مستحق للشركات الشقيقة')
    ) AS a (code, symbol, kind, name, name_ar)
    CROSS JOIN posting_accounts p
    JOIN chart_of_accounts l
      ON l.tenant_id = p.tenant_id AND l.company_id = p.company_id AND l.id = p.account_id
    WHERE p.symbol = 'sales_tax_payable'
      AND NOT EXISTS (
          SELECT 1 FROM chart_of_accounts c
          WHERE c.tenant_id = p.tenant_id AND c.company_id = p.company_id
            AND c.account_code = a.code AND c.deleted_at IS NULL);

    INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id)
    SELECT c.tenant_id, c.company_id, c.account_subtype, c.id
    FROM chart_of_accounts c
    JOIN posting_accounts p
      ON p.tenant_id = c.tenant_id AND p.company_id = c.company_id AND p.symbol = 'sales_tax_payable'
    WHERE c.deleted_at IS NULL
      AND (c.account_code, c.account_type, c.account_subtype) IN (
          ('1180', 'asset', 'intercompany_receivable'),
          ('2180', 'liability', 'intercompany_payable'))
    ON CONFLICT (tenant_id, company_id, symbol) DO NOTHING;
END
$erp$;`,
	} {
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
