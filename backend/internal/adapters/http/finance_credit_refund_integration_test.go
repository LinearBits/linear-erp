//go:build integration

package http_test

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestFinanceCreditRefund pays a customer's credit balance back and takes a
// supplier's back, against the real schema: the credits are consumed oldest
// first, the party balance, open items, statement and control accounts agree
// after each step, a retry does not pay twice, a void restores the credit,
// and a foreign credit refunded at another rate books the difference.
func TestFinanceCreditRefund(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Refund Tenant", "Refund Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"credit_refund_allocations", "invoice_allocations", "transaction_ledgers", "journals", "payments", "invoices",
			"customers", "vendors", "exchange_rates", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
	reg.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(fin, financeRepo, crudPort, nil))

	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-accountant", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.005 }
	_, err := fin.SeedChartOfAccounts(actx, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	var bankID string
	must("find bank account", db.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2
		AND account_code = '1010' AND is_active`, tenantID, companyID).Scan(&bankID))

	create := func(entity string, row map[string]any) string {
		t.Helper()
		id := uuid.NewString()
		row["id"], row["tenant_id"], row["company_id"] = id, tenantID, companyID
		_, err := crudPort.Create(actx, entity, row)
		must("create "+entity, err)
		return id
	}
	get := func(entity, id string) map[string]any {
		t.Helper()
		row, err := crudPort.Get(actx, entity, id)
		must("get "+entity, err)
		return row
	}
	customerID := create("Customer", map[string]any{"full_name": "Refund Customer"})
	supplierID := create("Vendor", map[string]any{"name": "Refund Supplier"})
	customerBalance := func() float64 { return conv.ToFloat64(get("Customer", customerID)["account_balance"]) }
	supplierBalance := func() float64 { return conv.ToFloat64(get("Vendor", supplierID)["current_balance"]) }
	reconciled := func(step string, receivable, payable float64) {
		t.Helper()
		rec, err := fin.GetSubledgerReconciliation(actx, financetypes.SubledgerReconciliationRequest{})
		must("reconcile", err)
		if !rec.Balanced || !near(rec.Receivable.Subledger, receivable) || !near(rec.Payable.Subledger, payable) {
			t.Fatalf("%s: reconciliation = %+v, want receivable %v and payable %v on both sides", step, rec, receivable, payable)
		}
	}
	openTotal := func(side, partyID, asOf string) float64 {
		t.Helper()
		open, err := fin.GetOpenItems(actx, financetypes.GetOpenItemsRequest{Side: side, PartyID: partyID, AsOf: asOf})
		must("open items", err)
		return open.Total
	}
	refundable := func(side, partyID, currency string) float64 {
		t.Helper()
		credit, err := fin.GetRefundableCredit(actx, financetypes.GetRefundableCreditRequest{Side: side, PartyID: partyID})
		must("refundable credit", err)
		for _, c := range credit.Currencies {
			if c.Currency == currency {
				return c.Available
			}
		}
		return 0
	}
	journalLines := func(paymentID string) map[string]float64 {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT l.account_id, COALESCE(l.customer_id, ''), COALESCE(l.supplier_id, ''), l.debit - l.credit
			FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
			WHERE j.tenant_id = $1 AND j.dedupe_key = 'payment:' || $2`, tenantID, paymentID)
		must("journal lines", err)
		defer rows.Close()
		out := map[string]float64{}
		for rows.Next() {
			var account, customer, supplier string
			var net float64
			must("scan line", rows.Scan(&account, &customer, &supplier, &net))
			if customer != "" {
				account += "/" + customer
			}
			if supplier != "" {
				account += "/" + supplier
			}
			out[account] += net
		}
		return out
	}

	// A credit note on Jan 15 and a receipt on account on Feb 1, with nothing
	// to apply them to: 400 of credit.
	cn, err := fin.Invoices().Create(actx, map[string]any{
		"invoice_type": "credit_note", "customer_id": customerID, "status": "sent", "invoice_date": "2026-01-15",
		"items": []any{map[string]any{"description": "Goodwill", "quantity": 1, "unit_price": 100}},
	})
	must("issue credit note", err)
	creditNoteID := crud.Stringify(cn["id"])
	note := conv.ToFloat64(cn["total"])
	receipt, err := fin.Payments().Create(actx, map[string]any{
		"payment_type": "receipt", "customer_id": customerID, "status": "completed", "amount": 300.0,
		"payment_method": "bank_transfer", "paid_at": "2026-02-01T00:00:00Z", "payment_number": "PAY-RF-1",
	})
	must("receive payment on account", err)
	receiptID := crud.Stringify(receipt["id"])
	credit := note + 300
	if !near(customerBalance(), -credit) || !near(refundable("receivable", customerID, "USD"), credit) {
		t.Fatalf("before the refund: balance %v, refundable %v, want -%v", customerBalance(), refundable("receivable", customerID, "USD"), credit)
	}
	reconciled("credit on account", -credit, 0)

	// More than the credit is refused, and nothing moves.
	_, err = fin.RefundCredit(actx, financetypes.RefundCreditRequest{
		Side: "receivable", PartyID: customerID, Amount: credit + 1, PaymentAccountID: bankID, Date: "2026-03-01", IdempotencyKey: "rf-over",
	})
	if err == nil || !strings.Contains(err.Error(), "or less") {
		t.Fatalf("an over-refund: %v", err)
	}

	// A partial refund on Mar 1 uses the credit note first, then the receipt.
	req := financetypes.RefundCreditRequest{
		Side: "receivable", PartyID: customerID, Amount: 250, PaymentAccountID: bankID, Date: "2026-03-01",
		Reference: "TRF-1", Notes: "Customer closed the account", IdempotencyKey: "rf-1",
	}
	first, err := fin.RefundCredit(actx, req)
	must("refund the customer", err)
	if len(first.Credits) != 2 || first.Credits[0].ID != creditNoteID || !near(first.Credits[0].Amount, note) ||
		first.Credits[1].ID != receiptID || !near(first.Credits[1].Amount, 250-note) || !near(first.Remaining, credit-250) {
		t.Fatalf("refund = %+v", first)
	}
	if got := get("Invoice", creditNoteID); got["status"] != "paid" || !near(conv.ToFloat64(got["balance_due"]), 0) {
		t.Fatalf("credit note after the refund = status %v, open %v", got["status"], got["balance_due"])
	}
	refundRow := get("Payment", first.PaymentID)
	if refundRow["payment_type"] != "customer_refund" || refundRow["direction"] != "out" || refundRow["status"] != "completed" ||
		refundRow["customer_name"] != "Refund Customer" || refundRow["bank_account"] != bankID {
		t.Fatalf("refund payment = %+v", refundRow)
	}
	var ar string
	must("AR account", db.QueryRow(ctx, `SELECT a.id FROM chart_of_accounts a WHERE a.tenant_id = $1 AND a.company_id = $2 AND a.account_code = '1100'`, tenantID, companyID).Scan(&ar))
	if lines := journalLines(first.PaymentID); len(lines) != 2 || !near(lines[ar+"/"+customerID], 250) || !near(lines[bankID], -250) {
		t.Fatalf("refund journal = %+v, want Dr AR (the customer) 250 / Cr bank 250", lines)
	}
	if !near(customerBalance(), -(credit-250)) || !near(openTotal("receivable", customerID, ""), -(credit-250)) {
		t.Fatalf("after the refund: balance %v, open %v, want -%v", customerBalance(), openTotal("receivable", customerID, ""), credit-250)
	}
	// Open items before the refund still show all of the credit.
	if got := openTotal("receivable", customerID, "2026-02-15"); !near(got, -credit) {
		t.Fatalf("open items on Feb 15 = %v, want -%v", got, credit)
	}
	reconciled("refunded", -(credit - 250), 0)

	// A retry with the same key returns the same refund and pays nothing more.
	again, err := fin.RefundCredit(actx, req)
	must("retry the refund", err)
	if !again.AlreadyRecorded || again.PaymentID != first.PaymentID || !near(customerBalance(), -(credit-250)) {
		t.Fatalf("retry = %+v, balance %v", again, customerBalance())
	}

	// The receipt and the credit note a refund paid back stay until it is voided.
	if _, err := fin.VoidPaymentAccounting(actx, financetypes.VoidPaymentAccountingRequest{PaymentID: receiptID}); err == nil ||
		!strings.Contains(err.Error(), "Void the refund first") {
		t.Fatalf("voiding the refunded receipt: %v", err)
	}
	if _, err := fin.Invoices().Update(actx, creditNoteID, map[string]any{"status": "cancelled"}); err == nil ||
		!strings.Contains(err.Error(), "Void the refund first") {
		t.Fatalf("cancelling the refunded credit note: %v", err)
	}

	// Voiding the refund gives the credit back.
	_, err = fin.VoidPaymentAccounting(actx, financetypes.VoidPaymentAccountingRequest{PaymentID: first.PaymentID, Reason: "sent to the wrong account"})
	must("void the refund", err)
	if got := get("Invoice", creditNoteID); !near(conv.ToFloat64(got["balance_due"]), note) || got["status"] == "paid" {
		t.Fatalf("credit note after the void = status %v, open %v", got["status"], got["balance_due"])
	}
	if !near(customerBalance(), -credit) || !near(refundable("receivable", customerID, "USD"), credit) || !near(openTotal("receivable", customerID, ""), -credit) {
		t.Fatalf("after the void: balance %v, refundable %v, open %v", customerBalance(), refundable("receivable", customerID, "USD"), openTotal("receivable", customerID, ""))
	}
	// Voided today, the refund still counts in what was open on Mar 2.
	if got := openTotal("receivable", customerID, "2026-03-02"); !near(got, -(credit - 250)) {
		t.Fatalf("open items on Mar 2 = %v, want -%v", got, credit-250)
	}
	reconciled("refund voided", -credit, 0)

	// All of it paid back today: nothing is left on the account.
	today := time.Now().UTC().Format("2006-01-02")
	second, err := fin.RefundCredit(actx, financetypes.RefundCreditRequest{
		Side: "receivable", PartyID: customerID, Amount: credit, PaymentAccountID: bankID, IdempotencyKey: "rf-2",
	})
	must("refund all of it", err)
	if !near(second.Remaining, 0) || !near(customerBalance(), 0) || !near(openTotal("receivable", customerID, ""), 0) {
		t.Fatalf("after the full refund: %+v, balance %v", second, customerBalance())
	}
	reconciled("refunded in full", 0, 0)
	statement, err := fin.CustomerStatement(actx, customerID, "2026-01-01", today)
	must("statement", err)
	labels := map[string]int{}
	for _, l := range statement.Lines {
		labels[l.Description]++
	}
	if !near(statement.ClosingBalance, 0) || labels["Refund to customer"] != 2 || labels["Refund voided"] != 1 {
		t.Fatalf("statement = closing %v, lines %+v", statement.ClosingBalance, statement.Lines)
	}

	// Two refunds of the same credit at once: one pays, the other finds the
	// credit gone. Nothing is paid twice.
	racer := create("Customer", map[string]any{"full_name": "Racing Customer"})
	_, err = fin.Payments().Create(actx, map[string]any{
		"payment_type": "receipt", "customer_id": racer, "status": "completed", "amount": 100.0,
		"payment_method": "cash", "paid_at": "2026-02-01T00:00:00Z", "payment_number": "PAY-RF-RACE",
	})
	must("receive the racing customer's payment", err)
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = fin.RefundCredit(actx, financetypes.RefundCreditRequest{
				Side: "receivable", PartyID: racer, Amount: 80, PaymentAccountID: bankID, IdempotencyKey: fmt.Sprintf("rf-race-%d", i),
			})
		}(i)
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("concurrent refunds: %v / %v, want exactly one to pay", results[0], results[1])
	}
	if got := conv.ToFloat64(get("Customer", racer)["account_balance"]); !near(got, -20) || !near(refundable("receivable", racer, "USD"), 20) {
		t.Fatalf("after the race: balance %v, refundable %v, want -20 and 20", got, refundable("receivable", racer, "USD"))
	}
	reconciled("after the race", -20, 0)

	// A supplier owes back a EUR purchase credit note booked at 1.10 and 60 paid
	// ahead in dollars. The euros come back on Mar 1 at 1.25: AP is relieved
	// at 1.10 and the 15 difference is an exchange gain.
	_, err = db.Exec(ctx, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date)
		VALUES ($1, $3, $4, 'EUR', 'USD', 1.10, '2026-01-01'), ($2, $3, $4, 'EUR', 'USD', 1.25, '2026-02-15')`,
		uuid.NewString(), uuid.NewString(), tenantID, companyID)
	must("seed rates", err)
	pcn, err := fin.Invoices().Create(actx, map[string]any{
		"invoice_type": "purchase_credit_note", "supplier_id": supplierID, "status": "sent", "invoice_date": "2026-01-20",
		"currency": "EUR", "items": []any{map[string]any{"description": "Returned paper", "quantity": 1, "unit_price": 100}},
	})
	must("receive supplier credit note", err)
	if rate := conv.ToFloat64(get("Invoice", crud.Stringify(pcn["id"]))["exchange_rate"]); !near(rate, 1.10) {
		t.Fatalf("supplier credit note rate = %v, want 1.10", rate)
	}
	_, err = fin.Payments().Create(actx, map[string]any{
		"payment_type": "disbursement", "supplier_id": supplierID, "status": "completed", "amount": 60.0,
		"payment_method": "bank_transfer", "paid_at": "2026-02-01T00:00:00Z", "payment_number": "PAY-RF-2",
	})
	must("pay the supplier ahead", err)
	if !near(supplierBalance(), -170) || !near(refundable("payable", supplierID, "EUR"), 100) || !near(refundable("payable", supplierID, "USD"), 60) {
		t.Fatalf("supplier before the refund: balance %v", supplierBalance())
	}
	reconciled("supplier owes back", -20, -170)
	eur, err := fin.RefundCredit(actx, financetypes.RefundCreditRequest{
		Side: "payable", PartyID: supplierID, Amount: 100, Currency: "EUR", PaymentAccountID: bankID, Date: "2026-03-01", IdempotencyKey: "rf-sup-eur",
	})
	must("supplier refunds the euros", err)
	var apRelief, gain float64
	lines := journalLines(eur.PaymentID)
	for account, net := range lines {
		switch {
		case strings.HasSuffix(account, "/"+supplierID):
			apRelief += net
		case account != bankID:
			gain += net
		}
	}
	if len(lines) != 3 || !near(lines[bankID], 125) || !near(apRelief, -110) || !near(gain, -15) {
		t.Fatalf("supplier refund journal = %+v, want Dr bank 125 / Cr AP 110 / Cr exchange gain 15", lines)
	}
	if row := get("Payment", eur.PaymentID); row["payment_type"] != "supplier_refund" || row["direction"] != "in" || !near(conv.ToFloat64(row["exchange_rate"]), 1.25) {
		t.Fatalf("supplier refund payment = %+v", row)
	}
	_, err = fin.RefundCredit(actx, financetypes.RefundCreditRequest{
		Side: "payable", PartyID: supplierID, Amount: 40, PaymentAccountID: bankID, IdempotencyKey: "rf-sup-usd",
	})
	must("supplier refunds part of the dollars", err)
	if !near(supplierBalance(), -20) || !near(openTotal("payable", supplierID, ""), -20) || !near(refundable("payable", supplierID, "USD"), 20) {
		t.Fatalf("supplier after the refunds: balance %v, open %v", supplierBalance(), openTotal("payable", supplierID, ""))
	}
	reconciled("supplier refunded", -20, -20)
}

func TestFinanceCreditRefundManyPayments(t *testing.T) {
	for _, side := range []string{"receivable", "payable"} {
		t.Run(side, func(t *testing.T) {
			f, req := refundPaymentsFixture(t, side, 501)
			query := financetypes.GetRefundableCreditRequest{Side: side, PartyID: req.PartyID}
			var before financetypes.RefundableCredit
			f.must("preview", f.call(f.ctx, "getRefundableCredit", query, &before))
			if len(before.Currencies) != 1 {
				t.Fatalf("got %d currencies, want USD", len(before.Currencies))
			}
			credit := before.Currencies[0]
			if len(credit.Sources) != 501 || credit.Available != 15.03 || credit.Currency != "USD" {
				t.Fatalf("got %d sources and %s %.2f, want 501 and USD 15.03", len(credit.Sources), credit.Currency, credit.Available)
			}
			var posted financetypes.RefundCreditResponse
			f.must("refund", f.call(f.ctx, "refundCredit", req, &posted))
			if posted.JournalID == "" || len(posted.Credits) != 501 || posted.Remaining != 0.02 {
				t.Fatalf("got %d allocations, %.2f left, journal %q", len(posted.Credits), posted.Remaining, posted.JournalID)
			}
			for i, row := range posted.Credits {
				want := 0.03
				if i == 500 {
					want = 0.01
				}
				if row.ID != credit.Sources[i].ID || row.Amount != want || row.Number != fmt.Sprintf("RC-%05d", i+1) {
					t.Fatalf("allocation %d = %+v, preview = %+v", i, row, credit.Sources[i])
				}
			}
			var after financetypes.RefundableCredit
			f.must("preview after refund", f.call(f.ctx, "getRefundableCredit", query, &after))
			if len(after.Currencies) != 1 || len(after.Currencies[0].Sources) != 1 ||
				after.Currencies[0].Sources[0].ID != posted.Credits[500].ID || after.Currencies[0].Available != 0.02 {
				t.Fatal("the latest payment must retain two cents of credit")
			}
		})
	}
}

func TestFinanceCreditRefundOverflow(t *testing.T) {
	f, req := refundPaymentsFixture(t, "receivable", pagination.MaxUnpagedRows+1)
	check := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%d open payments", pagination.MaxUnpagedRows)) {
			t.Fatalf("expected the open payment limit, got %v", err)
		}
	}
	_, err := f.fin.GetRefundableCredit(f.ctx, financetypes.GetRefundableCreditRequest{Side: req.Side, PartyID: req.PartyID})
	check(err)
	_, err = f.fin.RefundCredit(f.ctx, req)
	check(err)
}

func refundPaymentsFixture(t *testing.T, side string, count int) (*cashFixture, financetypes.RefundCreditRequest) {
	t.Helper()
	f := newCashFixture(t)
	tx, err := f.db.Begin(f.ctx)
	f.must("begin refund fixture", err)
	t.Cleanup(func() {
		if err := tx.Rollback(context.Background()); err != nil {
			t.Errorf("roll back refund fixture: %v", err)
		}
	})
	f.ctx = db.ContextWithTx(f.ctx, tx)
	var partyID string
	if side == "receivable" {
		partyID = f.create("Customer", map[string]any{"full_name": "Many receipts"})
	} else {
		partyID = f.create("Vendor", map[string]any{"name": "Many payments"})
	}
	_, err = tx.Exec(f.ctx, `INSERT INTO payments
		(id, tenant_id, company_id, customer_id, supplier_id, payment_type, direction, status,
		 currency, exchange_rate, amount, paid_at, payment_number)
		SELECT left($3::text, 20) || lpad(n::text, 5, '0'), $1::uuid, $2,
			CASE WHEN $4 THEN $3 END, CASE WHEN NOT $4 THEN $3 END,
			CASE WHEN $4 THEN 'receipt' ELSE 'disbursement' END,
			CASE WHEN $4 THEN 'in' ELSE 'out' END, 'completed',
			'USD', 1, 0.03, '2026-01-01T00:00:00Z', 'RC-' || lpad(n::text, 5, '0')
		FROM generate_series($5::integer, 1, -1) n`, f.tenantID, f.companyID, partyID, side == "receivable", count)
	f.must("seed payments", err)
	return f, financetypes.RefundCreditRequest{
		Side: side, PartyID: partyID, Amount: 15.01, PaymentAccountID: f.account("1010"), IdempotencyKey: "many-payments",
	}
}
