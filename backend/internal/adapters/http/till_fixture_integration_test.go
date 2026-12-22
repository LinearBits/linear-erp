//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// tillFixture is a company with a chart of accounts and one open till.
type tillFixture struct {
	db                                     *pgxpool.Pool
	ctx, scoped                            context.Context
	services                               posMoneyServices
	pos                                    posservice.Service
	tenantID, companyID, register, session string
}

func newTillFixture(t *testing.T) tillFixture {
	t.Helper()
	db, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"1010", "Bank", "asset", "bank"},
		{"1030", "Card Clearing", "asset", "card_clearing"},
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"1200", "Inventory", "asset", "inventory"},
		{"2200", "Sales Tax Payable", "liability", "current_liability"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
	})
	services := newPOSMoneyServices(t, db)
	register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
	return tillFixture{
		db: db, ctx: ctx, services: services, tenantID: tenantID, companyID: companyID, register: register, session: session,
		scoped: tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-till-user", Role: "tenant_admin"}),
		pos: posservice.NewService(httpTestDepsWith(services.crud, pluginkit.ServiceDeps{
			Config: testutil.Config(), DB: db, TxMgr: services.txMgr,
		}), posrepo.NewRepository(db).WithSalePayments(func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
			return finrepo.NewDocumentsPort(db), nil
		})),
	}
}

// product adds an untracked product at price.
func (f tillFixture) product(t *testing.T, name string, price int64) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, is_active, cost_price, track_inventory) VALUES ($1, $2, $3, $4, $5, $6, true, 0, false)`,
		id, f.tenantID, f.companyID, name, price, "TILL-"+id[:8]); err != nil {
		t.Fatal(err)
	}
	return id
}

// cashSale is one unit of each product, paid in cash.
func (f tillFixture) cashSale(price int64, products ...string) salestypes.ProcessSaleRequest {
	unit := decimal.NewFromInt(price)
	total := unit.Mul(decimal.NewFromInt(int64(len(products))))
	req := salestypes.ProcessSaleRequest{
		TenantID: f.tenantID, CompanyID: f.companyID, SessionID: f.session, RegisterID: f.register,
		IdempotencyKey: uuid.NewString(), WarehouseID: testutil.SaleFixtureWarehouseID,
		PaymentMethod: "cash", Subtotal: total, Total: total, AmountReceived: total,
	}
	for _, id := range products {
		req.Items = append(req.Items, salestypes.ProcessSaleItem{ProductID: id, Quantity: 1, UnitPrice: unit, LineTotal: unit})
	}
	return req
}
