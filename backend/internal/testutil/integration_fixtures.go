package testutil

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// Fixed UUIDs for idempotent HTTP flow integration tests.
const (
	FlowTestTenantUUID  = "a1000001-0001-4001-8001-000000000001"
	FlowTestTenantUUID2 = "a1000001-0001-4001-8001-000000000002"
	FlowTestCompanyID   = "b1000001-0001-4001-8001-000000000001"
	FlowTestCompanyID2  = "b1000001-0001-4001-8001-000000000002"
	AuthIntTenantUUID   = "a1000002-0002-4002-8002-000000000002"
	EntityIntTenantUUID = "a1000003-0003-4003-8003-000000000003"
	LogicIntTenantUUID  = "a1000004-0004-4004-8004-000000000004"

	SaleFixtureWarehouseID = "c1000001-0001-4001-8001-000000000001"
	SaleFixtureProductID   = "c1000001-0001-4001-8001-000000000002"
	SaleFixtureRegisterID  = "c1000001-0001-4001-8001-000000000003"
	SaleFixtureCustomerID  = "c1000001-0001-4001-8001-000000000004"
	SaleFixtureSessionID   = "c1000001-0001-4001-8001-000000000006"
	SaleFixtureCashierID   = "c1000001-0001-4001-8001-000000000007"
	InventoryWarehouseID   = "c1000002-0002-4002-8002-000000000001"
	InventoryProductID     = "c1000002-0002-4002-8002-000000000002"
	MovementProductID      = "c1000002-0002-4002-8002-000000000003"
	AccountingInvoiceID    = "c1000003-0003-4003-8003-000000000001"
	AccountingCustomerID   = "c1000003-0003-4003-8003-000000000002"

	ReceivingWarehouseID  = "c1000004-0004-4004-8004-000000000001"
	ReceivingProductID    = "c1000004-0004-4004-8004-000000000002"
	ReceivingPOID         = "c1000004-0004-4004-8004-000000000003"
	ReceivingStockLevelID = "c1000004-0004-4004-8004-000000000004"
	ReceivingSupplierID   = "c1000004-0004-4004-8004-000000000005"

	SupportCaseID = "c1000008-0008-4008-8008-000000000001"

	EventFixtureID = "c1000009-0009-4009-8009-000000000001"

	FixedAssetID = "c1000010-0010-4010-8010-000000000001"

	//nolint:gosec // G101: deterministic test fixture UUID, not credentials.
	FlowAPIKeyUserID = "c1000014-0014-4014-8014-000000000002"
	FlowWorkflowID   = "c1000014-0014-4014-8014-000000000003"

	PayrollRunID     = "c1000015-0015-4015-8015-000000000001"
	PayrollPayslipID = "c1000015-0015-4015-8015-000000000002"

	LoyaltyLedgerID   = "c1000016-0016-4016-8016-000000000001"
	LoyaltyRewardID   = "c1000016-0016-4016-8016-000000000002"
	LoyaltyAccountID  = "acc-flow-1"
	LoyaltyCustomerID = "c1000016-0016-4016-8016-000000000003"
)

// SeedIntegrationTenantAndCompany inserts tenant + company rows for flow tests.
func SeedIntegrationTenantAndCompany(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID, tenantName, companyName string) {
	tb.Helper()
	_, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`, tenantID, tenantName)
	require.NoError(tb, err, "insert tenant")
	_, err = db.Exec(ctx, `
		INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD')
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			name = EXCLUDED.name`, companyID, tenantID, companyName)
	require.NoError(tb, err, "insert company")
	_, err = db.Exec(ctx, `
		INSERT INTO tax_zones (id, tenant_id, company_id, name, is_default)
		SELECT $1, $2, $3, 'Integration zero-tax zone', true
		WHERE NOT EXISTS (
			SELECT 1 FROM tax_zones WHERE tenant_id = $2 AND company_id = $3
			  AND is_default = true AND COALESCE(archived, false) = false
		) ON CONFLICT (id) DO NOTHING`, "flow-tax-zone-"+companyID, tenantID, companyID)
	require.NoError(tb, err, "insert explicit zero-tax zone")
}

// SeedDefaultFlowTenantAndCompany uses FlowTestTenantUUID and FlowTestCompanyID.
func SeedDefaultFlowTenantAndCompany(ctx context.Context, tb testing.TB, db *pgxpool.Pool) (tenantID, companyID string) {
	tb.Helper()
	SeedIntegrationTenantAndCompany(ctx, tb, db, FlowTestTenantUUID, FlowTestCompanyID, "Flow Integration Tenant", "Flow Integration Company")
	return FlowTestTenantUUID, FlowTestCompanyID
}

// SeedMinimalSaleFixtures seeds product, warehouse, register, customer, and stock for sale flow tests.
func SeedMinimalSaleFixtures(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO warehouses (id, tenant_id, company_id, name)
		VALUES ($1, $2, $3, 'Integration Warehouse')
		ON CONFLICT (id) DO NOTHING`, SaleFixtureWarehouseID, tenantID, companyID)
	require.NoError(tb, err, "insert warehouse")

	_, err = db.Exec(ctx, `
		INSERT INTO products (id, tenant_id, company_id, name, price, cost_price, sku, allow_negative_stock)
		VALUES ($1, $2, $3, 'Integration Product', 10.00, 5.00, 'INT-PROD-1', false)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			cost_price = EXCLUDED.cost_price,
			allow_negative_stock = false`, SaleFixtureProductID, tenantID, companyID)
	require.NoError(tb, err, "insert product")

	_, err = db.Exec(ctx, `
		INSERT INTO registers (id, tenant_id, company_id, name, status)
		VALUES ($1, $2, $3, 'Integration Register', 'open')
		ON CONFLICT (id) DO UPDATE SET status = 'open'`, SaleFixtureRegisterID, tenantID, companyID)
	require.NoError(tb, err, "insert register")

	_, err = db.Exec(ctx, `
		INSERT INTO customers (id, tenant_id, company_id, full_name)
		VALUES ($1, $2, $3, 'Integration Customer')
		ON CONFLICT (id) DO NOTHING`, SaleFixtureCustomerID, tenantID, companyID)
	require.NoError(tb, err, "insert customer")

	_, err = db.Exec(ctx, `
		INSERT INTO employees (id, tenant_id, company_id, first_name, last_name)
		VALUES ($1, $2, $3, 'Integration', 'Cashier')
		ON CONFLICT (id) DO NOTHING`, SaleFixtureCashierID, tenantID, companyID)
	require.NoError(tb, err, "insert cashier employee")

	// Sales are rung on an open cashier session of the register.
	_, err = db.Exec(ctx, `
		INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance)
		VALUES ($1, $2, $3, $4, $5, 'open', 0)
		ON CONFLICT (id) DO UPDATE SET status = 'open', closed_at = NULL, closing_balance = NULL, variance = NULL,
			register_id = EXCLUDED.register_id, cashier_id = EXCLUDED.cashier_id`,
		SaleFixtureSessionID, tenantID, companyID, SaleFixtureRegisterID, SaleFixtureCashierID)
	require.NoError(tb, err, "insert cashier session")

	seedStockLevel(ctx, tb, db, "c1000001-0001-4001-8001-000000000005", tenantID, companyID, SaleFixtureProductID, SaleFixtureWarehouseID, 100)
	seedStrictStockPolicy(ctx, tb, db, tenantID, companyID)
}

// SeedInventoryFixtures seeds warehouse and product for inventory flow tests.
func SeedInventoryFixtures(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO warehouses (id, tenant_id, company_id, name)
		VALUES ($1, $2, $3, 'Integration Warehouse')
		ON CONFLICT (id) DO NOTHING`, InventoryWarehouseID, tenantID, companyID)
	require.NoError(tb, err, "insert warehouse")

	_, err = db.Exec(ctx, `
		INSERT INTO products (id, tenant_id, company_id, name, price, cost_price, sku, allow_negative_stock)
		VALUES ($1, $2, $3, 'Inventory Product', 5.00, 2.00, 'INV-1', false)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			cost_price = EXCLUDED.cost_price,
			allow_negative_stock = false`, InventoryProductID, tenantID, companyID)
	require.NoError(tb, err, "insert product")

	_, err = db.Exec(ctx, `
		INSERT INTO products (id, tenant_id, company_id, name, price, cost_price, sku, allow_negative_stock)
		VALUES ($1, $2, $3, 'Movement Product', 5.00, 2.00, 'MOV-1', false)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			cost_price = EXCLUDED.cost_price,
			allow_negative_stock = false`, MovementProductID, tenantID, companyID)
	require.NoError(tb, err, "insert movement product")

	seedStockLevel(ctx, tb, db, "c1000002-0002-4002-8002-000000000004", tenantID, companyID, InventoryProductID, InventoryWarehouseID, 50)
	seedStrictStockPolicy(ctx, tb, db, tenantID, companyID)
}

func seedStrictStockPolicy(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value)
		VALUES ($1, $2, $3, 'inventory', 'negative_stock', 'false'::jsonb)
		ON CONFLICT (id) DO UPDATE SET setting_value = EXCLUDED.setting_value`,
		"flow-negative-stock-"+companyID, tenantID, companyID)
	require.NoError(tb, err, "disable negative stock for strict flow fixtures")
}

func seedStockLevel(
	ctx context.Context,
	tb testing.TB,
	db *pgxpool.Pool,
	id, tenantID, companyID, productID, warehouseID string,
	quantity float64,
) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available, quantity_reserved)
		VALUES ($1, $2, $3, $4, $5, $6, $6, 0)
		ON CONFLICT (id) DO UPDATE SET
			quantity_on_hand = EXCLUDED.quantity_on_hand,
			quantity_available = EXCLUDED.quantity_available`,
		id, tenantID, companyID, productID, warehouseID, quantity)
	require.NoError(tb, err, "insert stock level %s", id)
}

// SeedAccountingFixtures seeds an issued, unpaid customer invoice and
// chart-of-accounts rows for finance flow tests.
func SeedAccountingFixtures(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO customers (id, tenant_id, company_id, full_name)
		VALUES ($1, $2, $3, 'Accounting Customer')
		ON CONFLICT (id) DO NOTHING`, AccountingCustomerID, tenantID, companyID)
	require.NoError(tb, err, "insert invoice customer")
	_, err = db.Exec(ctx, `
		INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, total, amount_paid, balance_due, payment_status, status)
		VALUES ($1, $2, $3, $4, 'INV-ACC-1', 100.00, 0, 100.00, 'unpaid', 'sent')
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			customer_id = EXCLUDED.customer_id,
			total = EXCLUDED.total,
			amount_paid = EXCLUDED.amount_paid,
			balance_due = EXCLUDED.balance_due,
			payment_status = EXCLUDED.payment_status,
			status = EXCLUDED.status`, AccountingInvoiceID, tenantID, companyID, AccountingCustomerID)
	require.NoError(tb, err, "insert invoice")
	SeedAccounts(ctx, tb, db, tenantID, companyID, []Account{
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
	})
}

// SeedReceivingFixtures seeds an approved PO, warehouse, product, and stock for receiving flow tests.
func SeedReceivingFixtures(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string) {
	tb.Helper()
	_, err := db.Exec(ctx, `
		INSERT INTO warehouses (id, tenant_id, company_id, name)
		VALUES ($1, $2, $3, 'Receiving Warehouse')
		ON CONFLICT (id) DO NOTHING`, ReceivingWarehouseID, tenantID, companyID)
	require.NoError(tb, err, "insert receiving warehouse")

	_, err = db.Exec(ctx, `
		INSERT INTO products (id, tenant_id, company_id, name, price, cost_price, sku)
		VALUES ($1, $2, $3, 'Receiving Product', 8.00, 4.00, 'RCV-1')
		ON CONFLICT (id) DO UPDATE SET cost_price = EXCLUDED.cost_price`, ReceivingProductID, tenantID, companyID)
	require.NoError(tb, err, "insert receiving product")

	// A purchase order names its supplier, and a receipt against it carries it.
	_, err = db.Exec(ctx, `
		INSERT INTO vendors (id, tenant_id, company_id, name, status)
		VALUES ($1, $2, $3, 'Receiving Supplier', 'active')
		ON CONFLICT (id) DO NOTHING`, ReceivingSupplierID, tenantID, companyID)
	require.NoError(tb, err, "insert receiving supplier")

	_, err = db.Exec(ctx, `
		INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, status, approved_at)
		VALUES ($1, $2, $3, $4, 'PO-RCV-1', 'approved', NOW())
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			supplier_id = EXCLUDED.supplier_id,
			status = EXCLUDED.status,
			approved_at = EXCLUDED.approved_at`, ReceivingPOID, tenantID, companyID, ReceivingSupplierID)
	require.NoError(tb, err, "insert approved purchase order")

	seedStockLevel(ctx, tb, db, ReceivingStockLevelID, tenantID, companyID, ReceivingProductID, ReceivingWarehouseID, 10)
}

// SeedReturnsLifecycleFixtures seeds a completed sale and pending POS return with restockable inventory.

// SeedPayrollTaxBrackets replaces the company's payroll income-tax table with
// bands of (annual upper bound, percent); a zero bound is the open top band.
func SeedPayrollTaxBrackets(ctx context.Context, tb testing.TB, db *pgxpool.Pool, tenantID, companyID string, bands ...[2]float64) {
	tb.Helper()
	_, err := db.Exec(ctx, `DELETE FROM payroll_tax_brackets WHERE company_id = $1`, companyID)
	require.NoError(tb, err, "clear tax brackets")
	for i, b := range bands {
		var upTo any
		if b[0] > 0 {
			upTo = b[0]
		}
		_, err := db.Exec(ctx, `INSERT INTO payroll_tax_brackets (id, tenant_id, company_id, name, up_to, rate, sort_order)
			VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5, $6)`, tenantID, companyID, fmt.Sprintf("Band %d", i+1), upTo, b[1], (i+1)*10)
		require.NoError(tb, err, "insert tax bracket")
	}
}
