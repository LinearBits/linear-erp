//go:build integration

package http_test

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	giftcardsmodule "github.com/LinearBits/linear-erp/internal/modules/giftcards"
	giftcardsrepo "github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	giftcardsservice "github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// posMoneyAccountNet is the net debit (+) / credit (-) per account code over
// every posted journal whose dedupe key is one of keys.
func posMoneyAccountNet(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID string, keys ...string) map[string]float64 {
	t.Helper()
	rows, err := db.Query(ctx, `
		SELECT a.account_code, COALESCE(SUM(l.debit), 0)::float8 - COALESCE(SUM(l.credit), 0)::float8
		FROM journals j
		JOIN transaction_ledgers l ON l.journal_id = j.id AND l.deleted_at IS NULL
		JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE j.tenant_id = $1 AND j.company_id = $2 AND j.status = 'posted'
		  AND j.dedupe_key = ANY($3)
		GROUP BY a.account_code`, tenantID, companyID, keys)
	if err != nil {
		t.Fatalf("journal net: %v", err)
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var code string
		var net float64
		if err := rows.Scan(&code, &net); err != nil {
			t.Fatal(err)
		}
		if net = math.Round(net*100) / 100; net != 0 {
			out[code] = net
		}
	}
	return out
}

// assertCompanyJournalsBalance fails when any posted journal of the company
// has debits different from credits.
func assertCompanyJournalsBalance(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID string) {
	t.Helper()
	var unbalanced int
	if err := db.QueryRow(ctx, `
		SELECT count(*) FROM (
			SELECT j.id FROM journals j
			JOIN transaction_ledgers l ON l.journal_id = j.id AND l.deleted_at IS NULL
			WHERE j.tenant_id = $1 AND j.company_id = $2 AND j.status = 'posted'
			GROUP BY j.id
			HAVING abs(SUM(l.debit) - SUM(l.credit)) > 0.005
		) u`, tenantID, companyID).Scan(&unbalanced); err != nil {
		t.Fatalf("balance check: %v", err)
	}
	if unbalanced != 0 {
		t.Fatalf("%d posted journals do not balance", unbalanced)
	}
}

func posMoneyScalar(ctx context.Context, t *testing.T, db *pgxpool.Pool, query string, args ...any) float64 {
	t.Helper()
	var v float64
	if err := db.QueryRow(ctx, query, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return math.Round(v*100) / 100
}

type customerDueSettler interface {
	SettleCustomerDue(context.Context, salestypes.SettleCustomerDueRequest) (*salestypes.SettleCustomerDueResponse, error)
}

type posMoneyServices struct {
	sales   salesservice.Service
	finance financeservice.Service
	settler customerDueSettler
	crud    plugincaps.CRUDPort
	txMgr   *typedrepo.TxManager
	deps    pluginkit.ServiceDeps
}

// newPOSMoneyServices wires the sales service to the modules a till sale posts through.
func newPOSMoneyServices(t *testing.T, db *pgxpool.Pool) posMoneyServices {
	t.Helper()
	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db})
	salesSvc := salesservice.NewService(salesDeps)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	financeSvc := financeservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}), finrepo.NewRepository(db))
	salesDeps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	salesDeps.Registry.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, crudPort))
	registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
	salesDeps.Registry.Register(plugincaps.CapLoyaltyPoints, integrationLoyaltyPointsPort(db))
	registerIntegrationCorePorts(salesDeps)
	salesDeps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(financeSvc))
	salesDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	salesDeps.Registry.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	giftCardSvc := giftcardsservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}), giftcardsrepo.NewRepository(db))
	salesDeps.Registry.Register(plugincaps.CapGiftCard, giftcardsmodule.NewGiftCardPort(giftCardSvc))
	customersSvc := customersservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	salesDeps.Registry.Register(plugincaps.CapCustomerCredit,
		customersSvc)
	settler, ok := salesSvc.(customerDueSettler)
	if !ok {
		t.Fatal("sales service does not settle customer balances")
	}
	return posMoneyServices{sales: salesSvc, finance: financeSvc, settler: settler, crud: crudPort, txMgr: txMgr, deps: salesDeps}
}

// TestPOSMoneyFlowIntegration follows money and stock through the POS flows
// on Postgres: sale → void leaves stock, drawer, payments and ledger where
// they started; an account sale → settlement clears the receivable once; two
// identical checkouts at the same time make one sale; a sale of a closed
// session cannot be voided.
func TestPOSMoneyFlowIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"1030", "Card Clearing", "asset", "card_clearing"},
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"1200", "Inventory", "asset", "inventory"},
		{"2151", "Tips Payable", "liability", "tips_payable"},
		{"2200", "Sales Tax Payable", "liability", "current_liability"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
	})

	// A product and customer of this test only, so other tests' sales do not
	// move the figures checked here.
	productID, stockID, customerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `
		INSERT INTO products (id, tenant_id, company_id, name, price, sku, is_active, cost_price, track_inventory, allow_negative_stock)
		VALUES ($1, $2, $3, 'Money Flow Product', 10.00, $4, true, 4, true, false)`,
		productID, tenantID, companyID, "MF-"+productID[:8]); err != nil {
		t.Fatalf("seed product: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available, quantity_reserved)
		VALUES ($1, $2, $3, $4, $5, 50, 50, 0)`,
		stockID, tenantID, companyID, productID, testutil.SaleFixtureWarehouseID); err != nil {
		t.Fatalf("seed stock: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO customers (id, tenant_id, company_id, full_name, allow_credit, credit_limit, account_balance)
		VALUES ($1, $2, $3, 'Money Flow Customer', true, 500, 0)`,
		customerID, tenantID, companyID); err != nil {
		t.Fatalf("seed customer: %v", err)
	}

	services := newPOSMoneyServices(t, db)
	salesSvc, settler, crudPort, txMgr := services.sales, services.settler, services.crud, services.txMgr

	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-money-user", Role: "tenant_admin"})
	saleRequest := func(sessionID, key, method string, qty int64, toAccount decimal.Decimal) salestypes.ProcessSaleRequest {
		total := decimal.NewFromInt(10 * qty)
		req := salestypes.ProcessSaleRequest{
			SessionID: sessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: key,
			CustomerID:     customerID,
			WarehouseID:    testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: productID, Quantity: float64(qty),
				UnitPrice: decimal.NewFromInt(10), LineTotal: total,
			}},
			PaymentMethod:   method,
			Subtotal:        total,
			Total:           total,
			AmountToAccount: toAccount,
		}
		if toAccount.IsZero() {
			req.AmountReceived = total
		}
		if sessionID == testutil.SaleFixtureSessionID {
			req.RegisterID = testutil.SaleFixtureRegisterID
		}
		return req
	}
	onHand := func(t *testing.T) float64 {
		return posMoneyScalar(ctx, t, db, `SELECT quantity_on_hand::float8 FROM stock_levels WHERE id = $1`, stockID)
	}
	sessionCash := func(t *testing.T) (sales, cash float64) {
		t.Helper()
		if err := db.QueryRow(ctx, `SELECT COALESCE(total_sales, 0)::float8, COALESCE(total_cash, 0)::float8 FROM cashier_sessions WHERE id = $1`,
			testutil.SaleFixtureSessionID).Scan(&sales, &cash); err != nil {
			t.Fatalf("session totals: %v", err)
		}
		return
	}

	t.Run("sale then void leaves stock, drawer, payments and ledger where they started", func(t *testing.T) {
		stockBefore := onHand(t)
		salesBefore, cashBefore := sessionCash(t)

		res, err := salesSvc.ProcessSaleTransaction(scoped, saleRequest(testutil.SaleFixtureSessionID, uuid.NewString(), "cash", 3, decimal.Zero))
		if err != nil {
			t.Fatalf("sale: %v", err)
		}
		saleID := res.SaleID
		if got := onHand(t); got != stockBefore-3 {
			t.Fatalf("stock after sale = %v, want %v", got, stockBefore-3)
		}
		if s, c := sessionCash(t); s != salesBefore+30 || c != cashBefore+30 {
			t.Fatalf("session after sale = %v/%v, want %v/%v", s, c, salesBefore+30, cashBefore+30)
		}
		sold := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+saleID)
		want := map[string]float64{"1000": 30, "4000": -30, "5000": 12, "1200": -12}
		if len(sold) != len(want) {
			t.Fatalf("sale journal = %v, want %v", sold, want)
		}
		for code, v := range want {
			if sold[code] != v {
				t.Fatalf("sale journal = %v, want %v", sold, want)
			}
		}

		if _, err := salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: saleID, Reason: "money flow void"}); err != nil {
			t.Fatalf("void: %v", err)
		}
		if got := onHand(t); got != stockBefore {
			t.Fatalf("stock after void = %v, want %v", got, stockBefore)
		}
		if s, c := sessionCash(t); s != salesBefore || c != cashBefore {
			t.Fatalf("session after void = %v/%v, want %v/%v", s, c, salesBefore, cashBefore)
		}
		if net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+saleID, "sale_void:"+saleID); len(net) != 0 {
			t.Fatalf("sale + void journals leave %v on the ledger, want nothing", net)
		}
		// A payment's direction carries its sign.
		paid := posMoneyScalar(ctx, t, db, `
			SELECT COALESCE(SUM(CASE WHEN direction = 'out' THEN -amount ELSE amount END), 0)::float8
			FROM payments WHERE tenant_id = $1 AND company_id = $2 AND reference_id = $3 AND status = 'completed'`,
			tenantID, companyID, saleID)
		if paid != 0 {
			t.Fatalf("payments of the voided sale net to %v, want 0", paid)
		}
		var invoiceStatus string
		if err := db.QueryRow(ctx, `SELECT status FROM invoices WHERE tenant_id = $1 AND sale_id = $2`, tenantID, saleID).Scan(&invoiceStatus); err != nil {
			t.Fatalf("sale invoice: %v", err)
		}
		if invoiceStatus != "voided" {
			t.Fatalf("invoice status = %q, want voided", invoiceStatus)
		}
		again, err := salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: saleID})
		if err != nil || !again.AlreadyVoided {
			t.Fatalf("retried void = %+v, %v; want already_voided", again, err)
		}
		if got := onHand(t); got != stockBefore {
			t.Fatalf("stock after retried void = %v, want %v", got, stockBefore)
		}
		assertCompanyJournalsBalance(ctx, t, db, tenantID, companyID)
	})

	t.Run("a tipped sale owes the tip to the session's cashier and a void voids it", func(t *testing.T) {
		req := saleRequest(testutil.SaleFixtureSessionID, uuid.NewString(), "cash", 1, decimal.Zero)
		req.TipAmount = decimal.RequireFromString("1.5")
		req.AmountReceived = req.Total.Add(req.TipAmount)
		res, err := salesSvc.ProcessSaleTransaction(scoped, req)
		if err != nil {
			t.Fatalf("tipped sale: %v", err)
		}
		tip := func() (status, employeeID, sessionID string, amount float64) {
			t.Helper()
			if err := db.QueryRow(ctx, `SELECT status, employee_id, cashier_session_id, amount::float8 FROM tip_entries WHERE tenant_id = $1 AND company_id = $2 AND sale_id = $3`,
				tenantID, companyID, res.SaleID).Scan(&status, &employeeID, &sessionID, &amount); err != nil {
				t.Fatalf("tip entry of the sale: %v", err)
			}
			return
		}
		if status, employeeID, sessionID, amount := tip(); status != "unpaid" || employeeID != testutil.SaleFixtureCashierID || sessionID != testutil.SaleFixtureSessionID || amount != 1.5 {
			t.Fatalf("tip = %s owed %v to %s on session %s; want unpaid 1.5 to the fixture cashier on the fixture session", status, amount, employeeID, sessionID)
		}
		if sold := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID); sold["1000"] != 11.5 || sold["2151"] != -1.5 || sold["4000"] != -10 {
			t.Fatalf("tipped sale journal = %v, want Dr cash 11.5 / Cr tips payable 1.5 / Cr revenue 10", sold)
		}
		if _, err := salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: res.SaleID, Reason: "tipped sale void"}); err != nil {
			t.Fatalf("void: %v", err)
		}
		if status, _, _, _ := tip(); status != "voided" {
			t.Fatalf("tip after the void = %s, want voided", status)
		}
		if net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID, "sale_void:"+res.SaleID); len(net) != 0 {
			t.Fatalf("tipped sale + void journals leave %v on the ledger, want nothing", net)
		}
	})

	t.Run("account sale then settlement clears the receivable once", func(t *testing.T) {
		res, err := salesSvc.ProcessSaleTransaction(scoped, saleRequest(testutil.SaleFixtureSessionID, uuid.NewString(), "account_credit", 2, decimal.NewFromInt(20)))
		if err != nil {
			t.Fatalf("account sale: %v", err)
		}
		saleID := res.SaleID
		if sold := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+saleID); sold["1100"] != 20 || sold["4000"] != -20 {
			t.Fatalf("account sale journal = %v, want Dr AR 20 / Cr revenue 20", sold)
		}
		balance := func() float64 {
			return posMoneyScalar(ctx, t, db, `SELECT account_balance::float8 FROM customers WHERE id = $1`, customerID)
		}
		invoice := func() (status string, due float64) {
			if err := db.QueryRow(ctx, `SELECT status, balance_due::float8 FROM invoices WHERE tenant_id = $1 AND sale_id = $2`, tenantID, saleID).Scan(&status, &due); err != nil {
				t.Fatalf("sale invoice: %v", err)
			}
			return
		}
		if b := balance(); b != 20 {
			t.Fatalf("customer balance after account sale = %v, want 20", b)
		}
		if st, due := invoice(); st != "sent" || due != 20 {
			t.Fatalf("invoice after account sale = %s/%v, want sent/20", st, due)
		}

		key := uuid.NewString()
		settle := salestypes.SettleCustomerDueRequest{
			CustomerID: customerID, Amount: decimal.NewFromInt(20), PaymentMethod: "cash", IdempotencyKey: key,
		}
		out, err := settler.SettleCustomerDue(scoped, settle)
		if err != nil {
			t.Fatalf("settle: %v", err)
		}
		if len(out.Allocations) != 1 || out.Allocations[0].SaleID != saleID || out.Unapplied != 0 {
			t.Fatalf("settlement allocations = %+v unapplied %v", out.Allocations, out.Unapplied)
		}
		if b := balance(); b != 0 {
			t.Fatalf("customer balance after settlement = %v, want 0", b)
		}
		if st, due := invoice(); st != "paid" || due != 0 {
			t.Fatalf("invoice after settlement = %s/%v, want paid/0", st, due)
		}
		var settlementKey string
		if err := db.QueryRow(ctx, `SELECT dedupe_key FROM journals WHERE id = $1`, out.JournalID).Scan(&settlementKey); err != nil {
			t.Fatalf("settlement journal: %v", err)
		}
		// The receivable is gone; the cash is in the drawer account, where a
		// cash sale puts it.
		net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+saleID, settlementKey)
		if net["1100"] != 0 || net["1000"] != 20 || net["4000"] != -20 {
			t.Fatalf("account sale + settlement = %v, want cash 20 / revenue -20 and no receivable", net)
		}

		replay, err := settler.SettleCustomerDue(scoped, settle)
		if err != nil || !replay.Replayed || replay.PaymentID != out.PaymentID {
			t.Fatalf("replayed settlement = %+v, %v; want the first payment replayed", replay, err)
		}
		if b := balance(); b != 0 {
			t.Fatalf("customer balance after replay = %v, want 0", b)
		}
		payments := posMoneyScalar(ctx, t, db, `SELECT count(*)::float8 FROM payments WHERE tenant_id = $1 AND customer_id = $2 AND payment_type = 'customer_settlement'`, tenantID, customerID)
		if payments != 1 {
			t.Fatalf("settlement payments = %v, want 1", payments)
		}
		assertCompanyJournalsBalance(ctx, t, db, tenantID, companyID)
	})

	t.Run("two identical checkouts at the same time make one sale", func(t *testing.T) {
		stockBefore := onHand(t)
		req := saleRequest(testutil.SaleFixtureSessionID, uuid.NewString(), "cash", 1, decimal.Zero)
		var wg sync.WaitGroup
		results := make([]*salestypes.ProcessSaleResponse, 2)
		errs := make([]error, 2)
		for i := range results {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i], errs[i] = salesSvc.ProcessSaleTransaction(scoped, req)
			}(i)
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("checkout %d: %v", i, err)
			}
		}
		if results[0].SaleID != results[1].SaleID || results[0].WasIdempotent == results[1].WasIdempotent {
			t.Fatalf("checkouts = %+v / %+v; want one sale and one replay", results[0], results[1])
		}
		if got := onHand(t); got != stockBefore-1 {
			t.Fatalf("stock = %v, want %v (one unit sold)", got, stockBefore-1)
		}
		sales := posMoneyScalar(ctx, t, db, `SELECT count(*)::float8 FROM sales WHERE tenant_id = $1 AND company_id = $2 AND idempotency_key = $3`,
			tenantID, companyID, req.IdempotencyKey)
		if sales != 1 {
			t.Fatalf("sales with the key = %v, want 1", sales)
		}
		if net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+results[0].SaleID); net["1000"] != 10 {
			t.Fatalf("journal = %v, want one cash debit of 10", net)
		}
	})

	t.Run("a sale of a closed session is refused a void and keeps its effects", func(t *testing.T) {
		register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
		req := saleRequest(session, uuid.NewString(), "cash", 1, decimal.Zero)
		req.RegisterID = register
		res, err := salesSvc.ProcessSaleTransaction(scoped, req)
		if err != nil {
			t.Fatalf("sale: %v", err)
		}
		if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET status = 'closed', closed_at = now() WHERE id = $1`, session); err != nil {
			t.Fatalf("close session: %v", err)
		}
		stock := onHand(t)
		_, err = salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: res.SaleID, Reason: "too late"})
		if !apperr.IsConflict(err) {
			t.Fatalf("void of a closed session's sale = %v, want conflict", err)
		}
		if got := onHand(t); got != stock {
			t.Fatalf("stock moved by a refused void: %v → %v", stock, got)
		}
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM sales WHERE id = $1`, res.SaleID).Scan(&status); err != nil || status != "completed" {
			t.Fatalf("sale status after refused void = %q, %v", status, err)
		}
		if net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale_void:"+res.SaleID); len(net) != 0 {
			t.Fatalf("refused void posted %v", net)
		}
	})

	t.Run("an offline sale queued before a force close books as a late sale", func(t *testing.T) {
		register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
		if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET opened_at = now() - interval '2 hours' WHERE id = $1`, session); err != nil {
			t.Fatalf("backdate session: %v", err)
		}
		if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET status = 'force_closed', closed_at = now() - interval '1 minute', closing_balance = 0 WHERE id = $1`, session); err != nil {
			t.Fatalf("force close session: %v", err)
		}
		balanceBefore := posMoneyScalar(ctx, t, db, `SELECT COALESCE(current_balance, 0)::float8 FROM registers WHERE id = $1`, register)
		queuedAt := time.Now().Add(-30 * time.Minute).UTC()

		online := saleRequest(session, uuid.NewString(), "cash", 1, decimal.Zero)
		online.RegisterID = register
		if _, err := salesSvc.ProcessSaleTransaction(scoped, online); !apperr.IsConflict(err) {
			t.Fatalf("online sale on a force-closed session = %v, want conflict", err)
		}

		late := saleRequest(session, uuid.NewString(), "cash", 2, decimal.Zero)
		late.RegisterID = register
		late.QueuedAt = &queuedAt
		res, err := salesSvc.ProcessSaleTransaction(scoped, late)
		if err != nil {
			t.Fatalf("late sale: %v", err)
		}
		var marked bool
		var afterClose bool
		if err := db.QueryRow(ctx, `
			SELECT COALESCE((s.raw_payload->>'late_sale')::boolean, false), s.sale_date > c.closed_at
			FROM sales s JOIN cashier_sessions c ON c.id = s.session_id WHERE s.id = $1`, res.SaleID).Scan(&marked, &afterClose); err != nil {
			t.Fatalf("late sale row: %v", err)
		}
		if !marked || !afterClose {
			t.Fatalf("late sale marked=%v dated after close=%v, want both", marked, afterClose)
		}
		var sessionSales, sessionCash float64
		if err := db.QueryRow(ctx, `SELECT COALESCE(total_sales, 0)::float8, COALESCE(total_cash, 0)::float8 FROM cashier_sessions WHERE id = $1`, session).
			Scan(&sessionSales, &sessionCash); err != nil {
			t.Fatalf("session totals: %v", err)
		}
		if sessionSales != 0 || sessionCash != 0 {
			t.Fatalf("closed session totals moved to %v/%v by a late sale", sessionSales, sessionCash)
		}
		if got := posMoneyScalar(ctx, t, db, `SELECT COALESCE(current_balance, 0)::float8 FROM registers WHERE id = $1`, register); got != balanceBefore+20 {
			t.Fatalf("register balance = %v, want %v (the late cash is in the drawer)", got, balanceBefore+20)
		}
		if net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID); net["1000"] != 20 {
			t.Fatalf("late sale journal = %v, want a cash debit of 20", net)
		}
		// The closed session's summary lists it apart from the session's own takings.
		posSvc := posservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
			Config: testutil.Config(), DB: db, TxMgr: txMgr,
		}), posrepo.NewRepository(db))
		out, err := posSvc.GetSessionSummaryFromPayload(scoped, session)
		if err != nil {
			t.Fatalf("summary of the force-closed session: %v", err)
		}
		summary, _ := out.(map[string]any)["summary"].(map[string]any)
		lateRows, _ := summary["late_sales"].([]map[string]any)
		if len(lateRows) != 1 || lateRows[0]["id"] != res.SaleID {
			t.Fatalf("summary late_sales = %v, want the replayed sale", summary["late_sales"])
		}
		// The database still refuses an unmarked sale after the close.
		if _, err := db.Exec(ctx, `
			INSERT INTO sales (id, tenant_id, company_id, register_id, session_id, subtotal, total, status, sale_date)
			VALUES ($1, $2, $3, $4, $5, 5, 5, 'completed', now())`, uuid.NewString(), tenantID, companyID, register, session); err == nil {
			t.Fatal("an unmarked sale after the force close was accepted")
		}
	})
}
