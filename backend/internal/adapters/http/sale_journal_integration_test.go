//go:build integration

package http_test

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	customerstypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	giftcardsmodule "github.com/LinearBits/linear-erp/internal/modules/giftcards"
	giftcardsrepo "github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	giftcardsservice "github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type saleJournalAccount struct{ code, name, typ, subtype string }

func seedSaleJournalChart(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID string, accounts []saleJournalAccount) {
	t.Helper()
	rows := make([]testutil.Account, len(accounts))
	for i, a := range accounts {
		rows[i] = testutil.Account{Code: a.code, Name: a.name, Type: a.typ, Subtype: a.subtype}
	}
	testutil.SeedAccounts(ctx, t, db, tenantID, companyID, rows)
}

// saleJournalNet returns the net debit (+) / credit (-) per account code of
// the posted journal with the given idempotency reference, or nil if none.
func saleJournalNet(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, ref string) map[string]float64 {
	t.Helper()
	rows, err := db.Query(ctx, `
		SELECT a.account_code, COALESCE(SUM(l.debit), 0)::float8 - COALESCE(SUM(l.credit), 0)::float8
		FROM journals j
		JOIN transaction_ledgers l ON l.journal_id = j.id AND l.deleted_at IS NULL
		JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE j.tenant_id = $1 AND j.company_id = $2 AND j.dedupe_key = $3
		  AND j.status = 'posted'
		GROUP BY a.account_code`, tenantID, companyID, ref)
	if err != nil {
		t.Fatalf("query journal %s: %v", ref, err)
	}
	defer rows.Close()
	var out map[string]float64
	for rows.Next() {
		var code string
		var net float64
		if err := rows.Scan(&code, &net); err != nil {
			t.Fatal(err)
		}
		if out == nil {
			out = map[string]float64{}
		}
		out[code] = math.Round(net*100) / 100
	}
	return out
}

// journalRequest is finance's journal request row for a dedupe key, which
// exists only once the ledger refused the journal (one that posts on the first
// try leaves none).
type journalRequest struct {
	status, lastError, journalID string
	attempts                     int
}

func journalRequestFor(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, key string) (journalRequest, bool) {
	t.Helper()
	var r journalRequest
	err := db.QueryRow(ctx, `SELECT status, COALESCE(last_error, ''), COALESCE(journal_id, ''), attempts FROM journal_post_requests
		WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = $3`, tenantID, companyID, key).
		Scan(&r.status, &r.lastError, &r.journalID, &r.attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, false
	}
	if err != nil {
		t.Fatalf("journal request %s: %v", key, err)
	}
	return r, true
}

// TestPOSSaleJournalIntegration: a POS sale hands its journal to finance's
// journal request ledger, which posts it inside the sale transaction (tenders,
// revenue, COGS), a void posts the exact reversal, and a sale whose chart
// cannot take the journal still completes with the request kept pending, which
// a retry posts once the account exists.
func TestPOSSaleJournalIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `UPDATE products SET cost_price = 4, track_inventory = true, allow_negative_stock = true WHERE id = $1`, testutil.SaleFixtureProductID); err != nil {
		t.Fatalf("set product cost: %v", err)
	}
	for _, reset := range []string{
		`DELETE FROM journal_post_requests WHERE tenant_id = $1 AND company_id = $2`,
		`DELETE FROM posting_accounts WHERE tenant_id = $1 AND company_id = $2`,
		`DELETE FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2 AND NOT EXISTS (SELECT 1 FROM transaction_ledgers l WHERE l.account_id = chart_of_accounts.id) AND NOT EXISTS (SELECT 1 FROM budget_lines b WHERE b.account_id = chart_of_accounts.id)`,
	} {
		if _, err := db.Exec(ctx, reset, tenantID, companyID); err != nil {
			t.Fatalf("reset: %v", err)
		}
	}
	if _, err := db.Exec(ctx, `UPDATE chart_of_accounts SET is_active = false WHERE tenant_id = $1 AND company_id = $2 AND account_subtype = 'tips_payable'`, tenantID, companyID); err != nil {
		t.Fatalf("reset tips payable: %v", err)
	}
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"1030", "Card Clearing", "asset", "card_clearing"},
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"1200", "Inventory", "asset", "inventory"},
		{"2200", "Sales Tax Payable", "liability", "sales_tax_payable"},
		{"2350", "Gift Card Liability", "liability", "gift_card_liability"},
		{"2360", "Customer Credit Liability", "liability", "customer_credit_liability"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
		{"6360", "Customer Goodwill Expense", "expense", "customer_goodwill_expense"},
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	auditWriter := crud.NewRepoAuditWriter(entityRepo)
	crudPort := crud.NewCRUDPort(entityRepo)
	salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: auditWriter, TxMgr: txMgr, DB: db})
	salesSvc := salesservice.NewService(salesDeps)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	financeSvc := financeservice.NewService(
		httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}),
		finrepo.NewRepository(db),
	)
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

	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-sale-user", Role: "tenant_admin"})
	sellAt := func(t *testing.T, tip float64, queuedAt *time.Time) (string, error) {
		t.Helper()
		res, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			QueuedAt:  queuedAt,
			SessionID: testutil.SaleFixtureSessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: uuid.NewString(),
			CustomerID:     testutil.SaleFixtureCustomerID,
			RegisterID:     testutil.SaleFixtureRegisterID,
			WarehouseID:    testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: testutil.SaleFixtureProductID, Quantity: 2,
				UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(20),
			}},
			PaymentMethod:  "cash",
			Subtotal:       decimal.NewFromInt(20),
			Total:          decimal.NewFromInt(20),
			TipAmount:      decimal.NewFromFloat(tip),
			AmountReceived: decimal.NewFromFloat(20 + tip),
		})
		if err != nil {
			return "", err
		}
		return res.SaleID, nil
	}
	sell := func(t *testing.T, tip float64) string {
		t.Helper()
		saleID, err := sellAt(t, tip, nil)
		if err != nil {
			t.Fatalf("sale: %v", err)
		}
		return saleID
	}

	t.Run("sale posts its journal and a void posts the exact reversal", func(t *testing.T) {
		saleID := sell(t, 0)
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+saleID)
		want := map[string]float64{"1000": 20, "4000": -20, "5000": 8, "1200": -8}
		for code, v := range want {
			if posted[code] != v {
				t.Fatalf("sale journal = %v, want %v", posted, want)
			}
		}
		if _, err := salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: saleID, Reason: "integration void"}); err != nil {
			t.Fatalf("void: %v", err)
		}
		reversal := saleJournalNet(ctx, t, db, tenantID, companyID, "sale_void:"+saleID)
		for code, v := range want {
			if reversal[code] != -v {
				t.Fatalf("void journal = %v, want the negation of %v", reversal, want)
			}
		}
	})

	t.Run("split cash and card sale debits the drawer and card clearing", func(t *testing.T) {
		res, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: uuid.NewString(),
			CustomerID:     testutil.SaleFixtureCustomerID,
			RegisterID:     testutil.SaleFixtureRegisterID,
			WarehouseID:    testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: testutil.SaleFixtureProductID, Quantity: 2,
				UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(20),
			}},
			PaymentMethod:  "split",
			SplitPayments:  []byte(`[{"method":"cash","amount":12},{"method":"card","amount":10}]`),
			Subtotal:       decimal.NewFromInt(20),
			Total:          decimal.NewFromInt(20),
			AmountReceived: decimal.NewFromInt(22),
		})
		if err != nil {
			t.Fatalf("split sale: %v", err)
		}
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID)
		if posted["1000"] != 10 || posted["1030"] != 10 || posted["4000"] != -20 {
			t.Fatalf("split sale journal = %v", posted)
		}
	})

	t.Run("unresolvable account refuses a live sale; a replayed one waits for its journal; retry posts it", func(t *testing.T) {
		// The posting profile maps no tips payable account. A sale rung up
		// now is refused with the reason; one an offline till already made is
		// booked and its journal waits until the account is set.
		seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{{"2150", "Staff Deposits", "asset", "other_asset"}})
		if _, err := sellAt(t, 2, nil); err == nil || !strings.Contains(err.Error(), "Tips payable") {
			t.Fatalf("live sale with no tips payable account: %v", err)
		}
		queuedAt := time.Now()
		saleID, err := sellAt(t, 2, &queuedAt)
		if err != nil {
			t.Fatalf("replayed sale: %v", err)
		}
		if got := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+saleID); got != nil {
			t.Fatalf("journal posted without a tips payable account: %v", got)
		}
		queued, ok := journalRequestFor(ctx, t, db, tenantID, companyID, "sale:"+saleID)
		if !ok || queued.status != "pending" || queued.lastError == "" || queued.attempts != 1 || queued.journalID != "" {
			t.Fatalf("queued request = %+v (found %v), want pending after one refused attempt", queued, ok)
		}

		seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{{"2151", "Tips Payable", "liability", "tips_payable"}})
		retrier, ok := salesSvc.(interface {
			RetryPendingSaleJournals(context.Context, salesservice.RetryPendingSaleJournalsRequest) (map[string]any, error)
		})
		if !ok {
			t.Fatal("sales service does not retry sale journals")
		}
		out, err := retrier.RetryPendingSaleJournals(scoped, salesservice.RetryPendingSaleJournalsRequest{})
		if err != nil {
			t.Fatalf("retry: %v", err)
		}
		if out["posted"] != 1 {
			t.Fatalf("retry = %v", out)
		}
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+saleID)
		if posted["1000"] != 22 || posted["2151"] != -2 || posted["4000"] != -20 {
			t.Fatalf("retried journal = %v", posted)
		}
		if done, _ := journalRequestFor(ctx, t, db, tenantID, companyID, "sale:"+saleID); done.status != "posted" || done.journalID == "" || done.lastError != "" || done.attempts != 2 {
			t.Fatalf("retried request = %+v, want posted with its journal", done)
		}
	})

	t.Run("gift card sold is a liability", func(t *testing.T) {
		var original *string
		if err := db.QueryRow(ctx, `SELECT product_type FROM products WHERE id = $1`, testutil.SaleFixtureProductID).Scan(&original); err != nil {
			t.Fatalf("read product type: %v", err)
		}
		if _, err := db.Exec(ctx, `UPDATE products SET product_type = 'gift_card' WHERE id = $1`, testutil.SaleFixtureProductID); err != nil {
			t.Fatalf("set gift card product: %v", err)
		}
		defer func() {
			_, _ = db.Exec(ctx, `UPDATE products SET product_type = $2 WHERE id = $1`, testutil.SaleFixtureProductID, original)
		}()
		saleID := sell(t, 0)
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+saleID)
		if posted["1000"] != 20 || posted["2350"] != -20 || posted["4000"] != 0 || posted["5000"] != 0 {
			t.Fatalf("gift card sale journal = %v", posted)
		}
		if queued, ok := journalRequestFor(ctx, t, db, tenantID, companyID, "sale:"+saleID); ok && queued.status != "posted" {
			t.Fatalf("gift card sale journal request = %+v, want none left open", queued)
		}
	})

	t.Run("open-value gift card line issues the card in the sale and books the liability; void takes it back", func(t *testing.T) {
		res, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: uuid.NewString(),
			RegisterID:     testutil.SaleFixtureRegisterID,
			WarehouseID:    testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromInt(30), IsGiftCard: true,
			}},
			PaymentMethod:  "cash",
			Subtotal:       decimal.NewFromInt(30),
			Total:          decimal.NewFromInt(30),
			AmountReceived: decimal.NewFromInt(30),
		})
		if err != nil {
			t.Fatalf("gift card sale: %v", err)
		}
		if len(res.GiftCards) != 1 || res.GiftCards[0].CardNumber == "" || res.GiftCards[0].PIN == "" || res.GiftCards[0].Amount != 30 {
			t.Fatalf("issued cards = %+v", res.GiftCards)
		}
		var balance float64
		if err := db.QueryRow(ctx, `SELECT COALESCE(balance, 0)::float8 FROM gift_cards WHERE id = $1`, res.GiftCards[0].CardID).Scan(&balance); err != nil || balance != 30 {
			t.Fatalf("card balance = %v, %v", balance, err)
		}
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID)
		if posted["1000"] != 30 || posted["2350"] != -30 || posted["4000"] != 0 {
			t.Fatalf("gift card line journal = %v", posted)
		}
		if _, err := salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: res.SaleID, Reason: "gift card void"}); err != nil {
			t.Fatalf("void: %v", err)
		}
		if err := db.QueryRow(ctx, `SELECT COALESCE(balance, 0)::float8 FROM gift_cards WHERE id = $1`, res.GiftCards[0].CardID).Scan(&balance); err != nil || balance != 0 {
			t.Fatalf("card balance after void = %v, %v", balance, err)
		}
	})

	t.Run("a gift card pays a sale only with the token its PIN check issued", func(t *testing.T) {
		approval.SetSigningSecret("sale-journal-gift-card")
		t.Cleanup(func() { approval.SetSigningSecret("") })
		sold, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: uuid.NewString(),
			RegisterID:     testutil.SaleFixtureRegisterID,
			WarehouseID:    testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: "gift_card", Quantity: 1, UnitPrice: decimal.NewFromInt(30), IsGiftCard: true,
			}},
			PaymentMethod:  "cash",
			Subtotal:       decimal.NewFromInt(30),
			Total:          decimal.NewFromInt(30),
			AmountReceived: decimal.NewFromInt(30),
		})
		if err != nil || len(sold.GiftCards) != 1 {
			t.Fatalf("sell a card: %+v, %v", sold, err)
		}
		card := sold.GiftCards[0]
		redeem := func(units int64, tokens map[string]string) (*salestypes.ProcessSaleResponse, error) {
			total := decimal.NewFromInt(10 * units)
			return salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
				SessionID: testutil.SaleFixtureSessionID,
				TenantID:  tenantID, CompanyID: companyID,
				IdempotencyKey: uuid.NewString(),
				RegisterID:     testutil.SaleFixtureRegisterID,
				WarehouseID:    testutil.SaleFixtureWarehouseID,
				Items: []salestypes.ProcessSaleItem{{
					ProductID: testutil.SaleFixtureProductID, Quantity: float64(units),
					UnitPrice: decimal.NewFromInt(10), LineTotal: total,
				}},
				PaymentMethod:  "gift_card",
				GiftCards:      []byte(`[{"card_id":"` + card.CardID + `","amount":` + total.String() + `}]`),
				GiftCardTokens: tokens,
				Subtotal:       total,
				Total:          total,
			})
		}
		if _, err := redeem(2, nil); apperr.HTTPStatus(err) != http.StatusForbidden {
			t.Fatalf("redeem without the PIN check = %v, want 403", err)
		}
		verified, err := giftCardSvc.VerifyCard(scoped, tenantID, card.CardNumber, card.PIN)
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		res, err := redeem(2, map[string]string{card.CardID: verified.RedemptionToken})
		if err != nil {
			t.Fatalf("redeem: %v", err)
		}
		var balance float64
		if err := db.QueryRow(ctx, `SELECT COALESCE(balance, 0)::float8 FROM gift_cards WHERE id = $1`, card.CardID).Scan(&balance); err != nil || balance != 10 {
			t.Fatalf("card balance = %v, %v; want 10", balance, err)
		}
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID)
		if posted["2350"] != 20 || posted["4000"] != -20 {
			t.Fatalf("gift card tender journal = %v", posted)
		}
		var stored string
		if err := db.QueryRow(ctx, `SELECT raw_payload::text FROM sales WHERE id = $1`, res.SaleID).Scan(&stored); err != nil || strings.Contains(stored, verified.RedemptionToken) {
			t.Fatalf("the sale stored the redemption token (%v)", err)
		}
		if _, err := redeem(1, map[string]string{card.CardID: verified.RedemptionToken}); apperr.HTTPStatus(err) != http.StatusForbidden {
			t.Fatalf("a spent token paid a second sale: %v", err)
		}
	})

	t.Run("store credit tender spends store credit, never the receivable, and relieves the customer credit liability", func(t *testing.T) {
		if _, err := db.Exec(ctx, `UPDATE customers SET store_credit_balance = 15, account_balance = 40 WHERE id = $1`, testutil.SaleFixtureCustomerID); err != nil {
			t.Fatalf("seed balances: %v", err)
		}
		res, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: uuid.NewString(),
			CustomerID:     testutil.SaleFixtureCustomerID,
			RegisterID:     testutil.SaleFixtureRegisterID,
			WarehouseID:    testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: testutil.SaleFixtureProductID, Quantity: 2,
				UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(20),
			}},
			PaymentMethod:  "split",
			SplitPayments:  []byte(`[{"method":"store_credit","amount":15},{"method":"cash","amount":5}]`),
			Subtotal:       decimal.NewFromInt(20),
			Total:          decimal.NewFromInt(20),
			AmountReceived: decimal.NewFromInt(20),
		})
		if err != nil {
			t.Fatalf("store credit sale: %v", err)
		}
		var receivable, storeCredit float64
		if err := db.QueryRow(ctx, `SELECT account_balance::float8, store_credit_balance::float8 FROM customers WHERE id = $1`, testutil.SaleFixtureCustomerID).
			Scan(&receivable, &storeCredit); err != nil {
			t.Fatal(err)
		}
		if receivable != 40 || storeCredit != 0 {
			t.Fatalf("after store credit sale: receivable %v (want 40), store credit %v (want 0)", receivable, storeCredit)
		}
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID)
		if posted["2360"] != 15 || posted["1000"] != 5 || posted["1100"] != 0 {
			t.Fatalf("store credit sale journal = %v", posted)
		}
		// Spending more store credit than the customer has is refused, even
		// though they carry a receivable.
		if _, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: uuid.NewString(),
			CustomerID:     testutil.SaleFixtureCustomerID,
			RegisterID:     testutil.SaleFixtureRegisterID,
			WarehouseID:    testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: testutil.SaleFixtureProductID, Quantity: 2,
				UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(20),
			}},
			PaymentMethod:  "store_credit",
			Subtotal:       decimal.NewFromInt(20),
			Total:          decimal.NewFromInt(20),
			AmountReceived: decimal.NewFromInt(20),
		}); err == nil {
			t.Fatal("a store credit sale without store credit succeeded")
		}
		// The void gives the store credit back.
		if _, err := salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: res.SaleID, Reason: "store credit void"}); err != nil {
			t.Fatalf("void: %v", err)
		}
		if err := db.QueryRow(ctx, `SELECT account_balance::float8, store_credit_balance::float8 FROM customers WHERE id = $1`, testutil.SaleFixtureCustomerID).
			Scan(&receivable, &storeCredit); err != nil {
			t.Fatal(err)
		}
		if receivable != 40 || storeCredit != 15 {
			t.Fatalf("after void: receivable %v (want 40), store credit %v (want 15)", receivable, storeCredit)
		}
	})

	t.Run("goodwill store credit books goodwill expense against the customer credit liability", func(t *testing.T) {
		if _, err := db.Exec(ctx, `UPDATE customers SET store_credit_balance = 0, account_balance = 40 WHERE id = $1`, testutil.SaleFixtureCustomerID); err != nil {
			t.Fatalf("seed balances: %v", err)
		}
		custDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db})
		custDeps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(financeSvc, crudPort))
		goodwill := customersservice.NewService(custDeps)
		req := customerstypes.IssueGoodwillStoreCreditRequest{
			CustomerID: testutil.SaleFixtureCustomerID, Amount: 12.5, Reason: "damaged in delivery", IdempotencyKey: "it-goodwill-" + uuid.NewString(),
		}
		res, err := goodwill.IssueGoodwillStoreCredit(scoped, req)
		if err != nil {
			t.Fatalf("goodwill: %v", err)
		}
		// A retried request is a replay: no second credit, no second journal.
		if again, err := goodwill.IssueGoodwillStoreCredit(scoped, req); err != nil || !again.Idempotent {
			t.Fatalf("replay: %+v %v", again, err)
		}
		var receivable, storeCredit float64
		if err := db.QueryRow(ctx, `SELECT account_balance::float8, store_credit_balance::float8 FROM customers WHERE id = $1`, testutil.SaleFixtureCustomerID).
			Scan(&receivable, &storeCredit); err != nil {
			t.Fatal(err)
		}
		if receivable != 40 || storeCredit != 12.5 || res.StoreCreditBalance != 12.5 {
			t.Fatalf("after goodwill: receivable %v (want 40), store credit %v (want 12.5), res %+v", receivable, storeCredit, res)
		}
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "store-credit-goodwill:"+req.IdempotencyKey)
		if len(posted) != 2 || posted["6360"] != 12.5 || posted["2360"] != -12.5 {
			t.Fatalf("goodwill journal = %v", posted)
		}
	})
}
