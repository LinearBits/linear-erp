//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPOSTendersIntegration pays till sales on account, by wallet, by bank
// transfer and by cheque: each posts to its own account, keeps its reference,
// counts in the shift's takings, stops at the credit limit, and comes undone.
func TestPOSTendersIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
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
	productID, customerID := uuid.NewString(), uuid.NewString()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO products (id, tenant_id, company_id, name, price, sku, is_active, cost_price, track_inventory) VALUES ($1, $2, $3, 'Tender Product', 10, $4, true, 0, false)`,
			[]any{productID, tenantID, companyID, "TP-" + productID[:8]}},
		{`INSERT INTO customers (id, tenant_id, company_id, full_name, allow_credit, credit_limit, account_balance) VALUES ($1, $2, $3, 'Tender Customer', true, 50, 0)`,
			[]any{customerID, tenantID, companyID}},
	} {
		if _, err := db.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	services := newPOSMoneyServices(t, db)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-tender-user", Role: "tenant_admin"})
	register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
	type part struct {
		method, reference string
		amount            int64
	}
	request := func(qty int64, parts ...part) salestypes.ProcessSaleRequest {
		total := decimal.NewFromInt(10 * qty)
		req := salestypes.ProcessSaleRequest{
			TenantID: tenantID, CompanyID: companyID, SessionID: session, RegisterID: register,
			IdempotencyKey: uuid.NewString(), CustomerID: customerID, WarehouseID: testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: productID, Quantity: float64(qty), UnitPrice: decimal.NewFromInt(10), LineTotal: total,
			}},
			PaymentMethod: parts[0].method, Subtotal: total, Total: total,
		}
		var splits []map[string]any
		for _, p := range parts {
			amount := decimal.NewFromInt(p.amount)
			if len(parts) > 1 {
				req.PaymentMethod = "split"
				splits = append(splits, map[string]any{"method": p.method, "amount": p.amount})
			}
			if p.method == "account_credit" {
				req.AmountToAccount = amount
			} else {
				req.AmountReceived = req.AmountReceived.Add(amount)
			}
			if p.reference != "" {
				req.PaymentDetails.TenderReferences = append(req.PaymentDetails.TenderReferences,
					salestypes.SaleTenderReference{Method: p.method, Amount: amount, Reference: p.reference})
			}
		}
		if splits != nil {
			raw, err := json.Marshal(splits)
			if err != nil {
				t.Fatal(err)
			}
			req.SplitPayments = raw
		}
		return req
	}
	balance := func() float64 {
		return posMoneyScalar(ctx, t, db, `SELECT account_balance::float8 FROM customers WHERE id = $1`, customerID)
	}
	posSvc := posservice.NewService(httpTestDepsWith(services.crud, pluginkit.ServiceDeps{
		Config: testutil.Config(), DB: db, TxMgr: services.txMgr,
	}), posrepo.NewRepository(db).WithSalePayments(func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
		return finrepo.NewDocumentsPort(db), nil
	}))
	takings := func(ctx context.Context) map[string]float64 {
		t.Helper()
		out, err := posSvc.GetSessionSummaryFromPayload(ctx, session)
		if err != nil {
			t.Fatalf("session summary: %v", err)
		}
		summary, _ := out.(map[string]any)["summary"].(map[string]any)
		byTender, _ := summary["takings_by_tender"].(map[string]float64)
		return byTender
	}

	mixed := request(5, part{"account_credit", "", 20}, part{"check", "004512", 15}, part{"cash", "", 15})
	res, err := services.sales.ProcessSaleTransaction(scoped, mixed)
	if err != nil {
		t.Fatalf("split sale: %v", err)
	}
	if net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID); net["1100"] != 20 || net["1010"] != 15 || net["1000"] != 15 || net["4000"] != -50 {
		t.Fatalf("split sale journal = %v, want receivable 20, bank 15, cash 15, revenue -50", net)
	}
	if b := balance(); b != 20 {
		t.Fatalf("the customer owes %v, want 20", b)
	}
	again, err := services.sales.ProcessSaleTransaction(scoped, mixed)
	if err != nil || !again.WasIdempotent || again.SaleID != res.SaleID || balance() != 20 {
		t.Fatalf("repeated request = %+v, %v, owes %v; want the first sale and one charge", again, err, balance())
	}
	var kept string
	if err := db.QueryRow(ctx, `SELECT raw_payload->'payment_details'->'tender_references'->0->>'reference' FROM sales WHERE id = $1`, res.SaleID).Scan(&kept); err != nil || kept != "004512" {
		t.Fatalf("cheque number kept = %q, %v", kept, err)
	}

	for _, p := range []part{{"mobile_payment", "WLT-1", 10}, {"bank_transfer", "TRX-1", 10}, {"bank_transfer", "", 10}} {
		if _, err := services.sales.ProcessSaleTransaction(scoped, request(1, p)); err != nil {
			t.Fatalf("%s sale (reference %q): %v", p.method, p.reference, err)
		}
	}
	got := takings(scoped)
	want := map[string]float64{"account_credit": 20, "check": 15, "cash": 15, "mobile": 10, "bank_transfer": 20}
	for key, amount := range want {
		if got[key] != amount {
			t.Errorf("shift takings by %s = %v, want %v (all: %v)", key, got[key], amount, got)
		}
	}

	if _, err := services.sales.ProcessSaleTransaction(scoped, request(1, part{"check", "", 10})); !apperr.IsClientStatus(err) || !strings.Contains(err.Error(), "cheque number") {
		t.Fatalf("a cheque without its number = %v, want refused", err)
	}
	if _, err := services.sales.ProcessSaleTransaction(scoped, request(4, part{"account_credit", "", 40})); !apperr.IsClientStatus(err) {
		t.Fatalf("a charge past the 50 limit = %v, want refused", err)
	}
	if b := balance(); b != 20 {
		t.Fatalf("a refused charge moved the balance to %v", b)
	}

	// Two tills charge the last of the limit at the same time: one may.
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := services.sales.ProcessSaleTransaction(scoped, request(3, part{"account_credit", "", 30}))
			errs <- err
		}()
	}
	refused := 0
	for range 2 {
		if err := <-errs; err != nil {
			if !apperr.IsClientStatus(err) {
				t.Fatalf("concurrent charge: %v", err)
			}
			refused++
		}
	}
	if refused != 1 || balance() != 50 {
		t.Fatalf("two charges of 30 on 30 left: %d refused, owes %v; want 1 and 50", refused, balance())
	}

	if _, err := services.sales.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: res.SaleID, Reason: "wrong basket"}); err != nil {
		t.Fatalf("void: %v", err)
	}
	if net := posMoneyAccountNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID, "sale_void:"+res.SaleID); len(net) != 0 {
		t.Fatalf("sale and void leave %v on the ledger", net)
	}
	if b := balance(); b != 30 {
		t.Fatalf("after the void the customer owes %v, want 30", b)
	}
	if after := takings(scoped); after["check"] != 0 || after["account_credit"] != 30 {
		t.Fatalf("takings after the void = %v, want no cheque and 30 on account", after)
	}
	assertCompanyJournalsBalance(ctx, t, db, tenantID, companyID)
}
