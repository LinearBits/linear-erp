//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
)

// What a payment or a credit settles, what an expense has to meet, who issues a
// credit note and what happens to a document that uses up a budget follow the
// company's own rules at once, and are as they always were without one.
func TestFlowsFinanceSpending(t *testing.T) {
	f := newFinanceFlow(t)
	t.Run("the invoices a payment or a credit settles", func(t *testing.T) { f.in(t).allocationRule() })
	t.Run("what an expense has to meet", func(t *testing.T) { f.in(t).expenseRule() })
	t.Run("who issues a credit note", func(t *testing.T) { f.in(t).creditNoteRule() })
	t.Run("a document that uses up a budget", func(t *testing.T) { f.in(t).budgetRule() })
}

// purchase is a supplier's bill or credit note of one line, saved by who.
func (f financeFlow) purchase(who *flowCompany, kind, supplier string, amount float64, line, fields map[string]any) answer {
	f.t.Helper()
	item := map[string]any{"description": "Leaflets", "quantity": 1, "unit_price": amount, "tax_rate": 0}
	maps.Copy(item, line)
	row := map[string]any{"invoice_type": kind, "status": "sent", "supplier_id": supplier, "items": []any{item}}
	maps.Copy(row, fields)
	return who.create(f.first, "Invoice", row)
}

func (f financeFlow) supplier() string {
	f.t.Helper()
	return fmt.Sprint(f.must("a supplier", f.create(f.first, "Vendor", map[string]any{"name": "Press " + uuid.NewString()[:8]}), http.StatusCreated).data["id"])
}

// namesRule fails unless a refusal leads to the company's own rule under key.
func (f financeFlow) namesRule(what string, got answer, key, words string) {
	f.t.Helper()
	f.says(what, got, words)
	if got.details["rule"] != key {
		f.t.Fatalf("%s: the refusal does not lead to %s: %v", what, key, got.details)
	}
}

func (f financeFlow) allocationRule() {
	const key = "finance.payment_allocation"
	// The rule below shows that a supplier is called vendor. The examples in the
	// rule editor have to teach the same words.
	examples, err := logicdefaults.ExtendedGoldenFixtures(key)
	if err != nil {
		f.t.Fatal(err)
	}
	taught := map[any]bool{}
	for _, example := range examples {
		taught[example.Input["party_type"]] = true
	}
	if !maps.Equal(taught, map[any]bool{"customer": true, "vendor": true}) {
		f.t.Errorf("the examples are about %v", taught)
	}
	item := f.product("Repairs", map[string]any{"tax_category": "exempt"})
	pay := func(party, id, invoice string, amount float64) string {
		f.t.Helper()
		row := map[string]any{
			"payment_type": "receipt", party: id, "amount": amount, "payment_method": "bank_transfer",
			"payment_account_id": f.accounts["1010"], "status": "completed", "paid_at": time.Now().UTC().Format(time.RFC3339),
		}
		if party == "supplier_id" {
			row["payment_type"] = "disbursement"
		}
		if invoice != "" {
			row["reference_type"], row["reference_id"] = "invoice", invoice
		}
		payment := fmt.Sprint(f.must("a payment", f.accountant.create(f.first, "Payment", row), http.StatusCreated).data["id"])
		// What a supplier is paid on account goes to their bills when the
		// supplier's page says so. What a customer pays goes by itself.
		if party == "supplier_id" && invoice == "" {
			f.must("apply it to the bills", f.accountant.do(f.first, "applyPaymentToOpenInvoices", map[string]any{"payment_id": payment}), http.StatusOK)
		}
		return payment
	}
	// settle gives a party invoices of 100, 60 and 30, due in that order. The
	// second is part-paid down to 20 by a payment that names it, and credited
	// with 50. Then 30 are paid on account.
	settle := func(when, party string, ruled bool, credited, paid []string) {
		f.t.Helper()
		id := f.client(nil)
		if party == "supplier_id" {
			id = f.supplier()
		}
		bill := func(kind string, amount float64, fields map[string]any) string {
			f.t.Helper()
			var got answer
			if party == "supplier_id" {
				kind = map[string]string{"sales": "purchase", "credit_note": "purchase_credit_note"}[kind]
				got = f.purchase(f.accountant, kind, id, amount, nil, fields)
			} else {
				fields["invoice_type"] = kind
				got = f.invoice(f.accountant, "sent", id, piece(item, 1, amount), fields)
			}
			return fmt.Sprint(f.must(when+", a "+kind, got, http.StatusCreated).data["id"])
		}
		var invoices []string
		for i, amount := range []float64{100, 60, 30} {
			invoices = append(invoices, bill("sales", amount, map[string]any{"due_at": time.Now().UTC().AddDate(0, 0, 10*(i+1)).Format(time.RFC3339)}))
		}
		left := func(what string, want []string) {
			f.t.Helper()
			for i, invoice := range invoices {
				sameMoney(f.t, fmt.Sprintf("%s, %s, %s: left on invoice %d", when, party, what, i+1), f.read("Invoice", invoice)["balance_due"], want[i])
			}
		}
		pay(party, id, invoices[1], 40)
		left("a payment that names the second", []string{"100", "20", "30"})
		note := bill("credit_note", 50, map[string]any{"credited_invoice_id": invoices[1]})
		left("a credit note for it", credited)
		payment := pay(party, id, "", 30)
		left("a payment on account", paid)
		for entity, id := range map[string]string{"Invoice": note, "Payment": payment} {
			if row := f.read(entity, id); ruledBy(row, key) != ruled {
				f.t.Errorf("%s, %s: the %s says of the rule %v", when, party, entity, row["raw_payload"])
			}
		}
	}
	usual := func(when string) {
		f.t.Helper()
		for _, party := range []string{"customer_id", "supplier_id"} {
			settle(when, party, false, []string{"70", "0", "30"}, []string{"40", "0", "30"})
		}
	}
	usual("without a rule")

	f.put(key, rule{
		reads: []string{"party_type", "source"}, answers: []string{"strategy", "allow_partial"},
		rows: [][]string{
			{`"customer"`, `"credit_note"`, `"newest_first"`, `false`},
			{`"customer"`, `"payment"`, `"largest_first"`, `true`},
			{`"vendor"`, ``, `"smallest_first"`, `false`},
			{``, ``, `"oldest_due_first"`, `true`},
		},
	})
	settle("under the rule", "customer_id", true, []string{"100", "0", "0"}, []string{"70", "0", "0"})
	settle("under the rule", "supplier_id", true, []string{"100", "0", "0"}, []string{"100", "0", "0"})

	f.turnOff(key)
	usual("after the rule")
}

// drawer is an open till with money in it.
func (f financeFlow) drawer() string {
	f.t.Helper()
	warehouse, register := uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Shop floor')`, warehouse, f.tenantID, f.companyID)
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Till', 'open')`,
		register, f.tenantID, f.companyID, warehouse)
	f.exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status) VALUES ($1, $2, $3, $4, 'Rana', 'active')`,
		uuid.NewString(), f.tenantID, f.companyID, f.userID)
	opened := f.must("open the till", f.do(f.first, "openPosSession", map[string]any{"register_id": register, "opening_balance": 2000}), http.StatusOK)
	session, _ := opened.data["session"].(map[string]any)
	return fmt.Sprint(session["id"])
}

// claim is an expense somebody files, before it is submitted.
func (f financeFlow) claim(who *flowCompany, category string, amount float64) string {
	f.t.Helper()
	return fmt.Sprint(f.must("a claim", who.create(f.first, "Expense", map[string]any{
		"amount": amount, "category": category, "description": "Claim " + uuid.NewString()[:8], "expense_date": time.Now().UTC().Format(time.DateOnly),
	}), http.StatusCreated).data["id"])
}

func (f financeFlow) submit(who *flowCompany, claim string) answer {
	f.t.Helper()
	return who.do(f.first, "submitExpenseForApproval", map[string]any{"expense_id": claim})
}

// paidExpense is an expense entered as already paid.
func (f financeFlow) paidExpense(who *flowCompany, category string, amount float64, fields map[string]any) answer {
	f.t.Helper()
	row := map[string]any{"amount": amount, "category": category, "description": "Bought", "payment_method": "bank_transfer", "idempotency_key": uuid.NewString()}
	maps.Copy(row, fields)
	return who.do(f.first, "recordPaidExpense", row)
}

func (f financeFlow) expenseRule() {
	const key = "finance.expense_policy"
	session := f.drawer()
	entered := map[string]func(category string, amount float64, fields map[string]any) answer{
		"entered as paid": func(category string, amount float64, fields map[string]any) answer {
			return f.paidExpense(f.accountant, category, amount, fields)
		},
		"paid from the drawer": func(category string, amount float64, fields map[string]any) answer {
			row := map[string]any{"session_id": session, "amount": amount, "category": category, "description": "Bought", "idempotency_key": uuid.NewString()}
			maps.Copy(row, fields)
			return f.do(f.first, "recordPettyCashExpense", row)
		},
	}
	submitted := func(what, claim, want string) map[string]any {
		f.t.Helper()
		got := f.must(what, f.submit(f.accountant, claim), http.StatusOK)
		row := f.read("Expense", claim)
		if got.data["status"] != want || row["status"] != want {
			f.t.Fatalf("%s: %v, stored as %v, want %s", what, got.data["status"], row["status"], want)
		}
		return row
	}
	usual := func(when string) {
		f.t.Helper()
		submitted(when+", a small claim for a gift", f.claim(f.accountant, "gifts", 20), "approved")
		submitted(when+", a claim for a taxi", f.claim(f.accountant, "transport", 140), "pending")
		submitted(when+", a claim without a receipt", f.claim(f.accountant, "supplies", 160), "pending")
		for way, enter := range entered {
			f.must(when+", a gift "+way, enter("gifts", 20, nil), http.StatusOK)
			got := f.must(when+", without a receipt, "+way, enter("supplies", 160, nil), http.StatusOK)
			if row, _ := got.data["expense"].(map[string]any); ruledBy(row, key) {
				f.t.Errorf("%s, %s: the expense names a rule: %v", when, way, row["raw_payload"])
			}
		}
	}
	usual("without a rule")

	f.put(key, rule{
		reads: []string{"category", "amount", "has_receipt"}, answers: []string{"allowed", "requires_receipt", "auto_approve", "reason"},
		rows: [][]string{
			{`"gifts"`, ``, ``, `false`, `false`, `false`, `"We buy no gifts"`},
			{``, `>= 150`, `false`, `true`, `true`, `true`, `"From 150 on we keep the receipt"`},
			{`"transport"`, ``, ``, `true`, `false`, `true`, `""`},
			{``, ``, ``, `true`, `false`, `false`, `"Checked by hand"`},
		},
	})
	const gifts = "expense does not satisfy company expense policy (We buy no gifts)"
	const receipt = "This expense needs its receipt (From 150 on we keep the receipt). Attach it, then try again"
	f.namesRule("a claim for a gift", f.submit(f.accountant, f.claim(f.accountant, "gifts", 20)), key, gifts)
	if row := submitted("a claim the rule approves", f.claim(f.accountant, "transport", 140), "approved"); !ruledBy(row, key) {
		f.t.Errorf("the claim does not name the rule: %v", row["raw_payload"])
	}
	claim := f.claim(f.accountant, "supplies", 160)
	f.namesRule("a claim without its receipt", f.submit(f.accountant, claim), key, receipt)
	f.must("attach the receipt", f.accountant.edit(f.first, "Expense", claim, map[string]any{
		"raw_payload": map[string]any{"receipt_urls": []string{"https://files.test/receipt.pdf"}},
	}), http.StatusOK)
	if row := submitted("the claim with its receipt", claim, "pending"); !ruledBy(row, key) || !strings.Contains(fmt.Sprint(row["raw_payload"]), "receipt.pdf") {
		f.t.Errorf("the claim keeps %v", row["raw_payload"])
	}
	if n := f.count(`approval_workflows WHERE entity_id = $1 AND status = 'pending' AND raw_payload->>'reference' LIKE '%(Checked by hand)'`, claim); n != 1 {
		f.t.Error("the approvers are not told the reason the rule gives")
	}
	for way, enter := range entered {
		f.namesRule("a gift "+way, enter("gifts", 20, nil), key, gifts)
		f.namesRule("without a receipt, "+way, enter("supplies", 160, nil), key, receipt)
		for with, fields := range map[string]map[string]any{"a receipt number": {"reference_number": "R-17"}, "a receipt at hand": {"has_receipt": true}} {
			got := f.must("with "+with+", "+way, enter("supplies", 160, fields), http.StatusOK)
			if row, _ := got.data["expense"].(map[string]any); !ruledBy(f.read("Expense", row["id"]), key) {
				f.t.Errorf("with %s, %s: the expense does not name the rule: %v", with, way, row["raw_payload"])
			}
		}
	}

	f.turnOff(key)
	usual("after the rule")
}

func (f financeFlow) creditNoteRule() {
	const key = "finance.credit_note_policy"
	item := f.product("Repairs", map[string]any{"tax_category": "exempt"})
	customer, vendor, supervisor := f.client(nil), f.supplier(), f.as("supervisor")
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value)
		VALUES ($1, $2, $3, 'sales', 'credit_note_window_days', '30')`, uuid.NewString(), f.tenantID, f.companyID)
	billed := func(daysAgo int) string {
		f.t.Helper()
		return fmt.Sprint(f.must("an invoice", f.invoice(f.accountant, "sent", customer, piece(item, 1, 500), map[string]any{
			"invoice_date": time.Now().UTC().AddDate(0, 0, -daysAgo).Format(time.DateOnly),
		}), http.StatusCreated).data["id"])
	}
	fresh, old := billed(1), billed(60)
	credit := func(who *flowCompany, status, invoice, reason string, amount float64) answer {
		f.t.Helper()
		fields := map[string]any{"invoice_type": "credit_note", "notes": reason}
		if invoice != "" {
			fields["credited_invoice_id"] = invoice
		}
		return f.invoice(who, status, customer, piece(item, 1, amount), fields)
	}
	// button is the credit note an invoice's own page makes.
	button := func(who *flowCompany, invoice, reason string, amount float64) answer {
		f.t.Helper()
		return who.do(f.first, "issueCreditNote", map[string]any{"invoice_id": invoice, "reason": reason, "lines": []any{map[string]any{"line": 0, "quantity": 0.1, "amount": amount}}})
	}
	const tooOld = "the company takes credit notes within 30 days of the invoice"
	usual := func(when string) {
		f.t.Helper()
		for _, invoice := range []string{fresh, ""} {
			f.must(when+", a credit note", credit(f.accountant, "sent", invoice, "Goodwill", 60), http.StatusCreated)
		}
		f.must(when+", from the invoice's page", button(f.accountant, fresh, "Goodwill", 60), http.StatusOK)
		f.says(when+", for an old invoice", credit(f.accountant, "sent", old, "Damaged", 10), tooOld)
		f.says(when+", for an old invoice, by a supervisor", credit(supervisor, "sent", old, "Damaged", 60), tooOld)
		f.must(when+", a supplier's credit note", f.purchase(f.accountant, "purchase_credit_note", vendor, 60, nil, nil), http.StatusCreated)
	}
	usual("without a rule")

	answers := []string{"allowed", "requires_approval", "auto_approve", "reason"}
	aboutCustomers := [][]string{
		{`"goodwill"`, ``, `false`, `true`, `false`, `"No credit for goodwill"`},
		{``, `>= 50`, `true`, `true`, `false`, `"From 50 on a second person looks"`},
		{`"damaged"`, ``, `true`, `false`, `true`, `""`},
		{``, ``, `true`, `false`, `false`, `""`},
	}
	f.put(key, rule{reads: []string{"reason", "credit_amount"}, answers: answers, rows: aboutCustomers})
	const goodwill, second = "credit note is not allowed under company credit-note policy (No credit for goodwill)",
		"This credit note needs a supervisor: From 50 on a second person looks. Ask a supervisor to issue it, or save it as a draft for one to issue"
	f.namesRule("for goodwill, by the owner", credit(f.flowCompany, "sent", fresh, "Goodwill", 10), key, goodwill)
	f.namesRule("for goodwill, a draft", credit(f.accountant, "draft", "", "Goodwill", 10), key, goodwill)
	f.namesRule("a large one from the invoice's page", button(f.accountant, fresh, "Wrong price", 60), key, second)
	f.must("a large one from the invoice's page, by the owner", button(f.flowCompany, fresh, "Wrong price", 60), http.StatusOK)
	for _, invoice := range []string{fresh, old, ""} {
		f.namesRule("a large one", credit(f.accountant, "sent", invoice, "Wrong price", 60), key, second)
		draft := f.must("a draft of it", credit(f.accountant, "draft", invoice, "Wrong price", 60), http.StatusCreated).data["id"]
		f.namesRule("the accountant issues the draft", f.issue(f.accountant, draft), key, second)
		f.must("a supervisor issues the draft", f.issue(supervisor, draft), http.StatusOK)
		if row := f.read("Invoice", draft); row["status"] == "draft" || !ruledBy(row, key) {
			f.t.Errorf("the credit note is %v and says of the rule %v", row["status"], row["raw_payload"])
		}
	}
	f.must("a small one for an old invoice, approved by the rule", credit(f.accountant, "sent", old, "Damaged", 10), http.StatusCreated)
	f.says("a small one for an old invoice, left to Settings", credit(supervisor, "sent", old, "Wrong price", 10), tooOld)
	f.must("a small one", credit(f.accountant, "sent", fresh, "Wrong price", 10), http.StatusCreated)
	f.must("a supplier's, under a rule about customers", f.purchase(f.accountant, "purchase_credit_note", vendor, 60, nil, nil), http.StatusCreated)

	f.put(key, rule{reads: []string{"party_type", "names_invoice"}, answers: answers, rows: [][]string{
		{`"vendor"`, ``, `false`, `false`, `false`, `"Suppliers send the money back"`},
		{`"customer"`, `false`, `true`, `true`, `false`, `"Say which invoice it is for"`},
		{``, ``, `true`, `false`, `true`, `""`},
	}})
	f.namesRule("a supplier's", f.purchase(f.accountant, "purchase_credit_note", vendor, 60, nil, nil), key, "Suppliers send the money back")
	f.must("a draft of a supplier's", f.purchase(f.accountant, "purchase_credit_note", vendor, 60, nil, map[string]any{"status": "draft"}), http.StatusCreated)
	f.namesRule("without an invoice", credit(f.accountant, "sent", "", "Wrong price", 5), key, "Say which invoice it is for")
	f.must("for an invoice", credit(f.accountant, "sent", fresh, "Wrong price", 5), http.StatusCreated)

	f.turnOff(key)
	usual("after the rule")
}

// budget puts a budget of 1,000 for this year on an account in force.
func (f financeFlow) budget(account string) {
	f.t.Helper()
	year := time.Now().UTC().Year()
	budget := f.must("a budget", f.create(f.first, "Budget", map[string]any{"name": "Budget " + account, "fiscal_year": fmt.Sprint(year)}), http.StatusCreated).data["id"]
	line := f.must("its line", f.create(f.first, "BudgetLine", map[string]any{
		"budget_id": budget, "account_id": f.accounts[account], "name": "Account " + account, "amount": 1000,
		"period_start": fmt.Sprintf("%d-01-01", year), "period_end": fmt.Sprintf("%d-12-31", year),
	}), http.StatusCreated).data["id"]
	f.must("approve the line", f.do(f.first, "approveBudgetLine", map[string]any{"id": line}), http.StatusOK)
	f.must("approve the budget", f.do(f.first, "approveBudget", map[string]any{"id": budget}), http.StatusOK)
}

// budgetWarnings is what a record keeps, or an answer says, about its budget.
func budgetWarnings(of map[string]any) string {
	if payload, ok := of["raw_payload"].(map[string]any); ok {
		of = payload
	}
	return fmt.Sprint(of["budget_warnings"])
}

func (f financeFlow) spent(account string) decimal.Decimal {
	f.t.Helper()
	var sum string
	if err := f.pool.QueryRow(f.t.Context(), `SELECT COALESCE(SUM(debit - credit), 0)::text FROM transaction_ledgers
		WHERE company_id = $1 AND account_id = $2`, f.companyID, f.accounts[account]).Scan(&sum); err != nil {
		f.t.Fatal(err)
	}
	return decimal.RequireFromString(sum)
}

func (f financeFlow) budgetRule() {
	const key = "budgeting.overage_policy"
	vendor, admin := f.supplier(), f.as("company_admin")
	// decide is an approver's answer to the request of a record, in the inbox.
	decide := func(who *flowCompany, record string) answer {
		f.t.Helper()
		var request string
		if err := f.pool.QueryRow(f.t.Context(), `SELECT id FROM approval_workflows WHERE entity_id = $1 AND status = 'pending'`, record).Scan(&request); err != nil {
			f.t.Fatal(err)
		}
		return who.do(f.first, "decideApprovalRequest", map[string]any{"approval_id": request, "decision": "approved"})
	}
	// ordered is a purchase order that waits for a supervisor. It counts
	// against the budget of the stock account its goods go to.
	manager, supervisor := f.as("manager"), f.as("supervisor")
	cups := f.product("Cups", map[string]any{"product_type": "physical", "track_inventory": true})
	ordered := func(who *flowCompany, amount float64) string {
		f.t.Helper()
		order := fmt.Sprint(f.must("a purchase order", who.create(f.first, "PurchaseOrder", map[string]any{
			"supplier_id": vendor, "currency": "USD", "items": []any{piece(cups, 1, amount)},
		}), http.StatusCreated).data["id"])
		f.must("submit the order", who.do(f.first, "approvePurchaseOrder", map[string]any{"purchase_order_id": order, "action": "submit"}), http.StatusOK)
		return order
	}
	orderKeeps := func(what, order, want string) {
		f.t.Helper()
		row := f.read("PurchaseOrder", order)
		if said := budgetWarnings(row); row["status"] != "approved" || want == "" && said != "<nil>" || !strings.Contains(said, want) {
			f.t.Fatalf("%s: the order is %v and keeps %s, want %q", what, row["status"], said, want)
		}
	}
	bill := func(who *flowCompany, account string, amount float64) answer {
		f.t.Helper()
		return f.purchase(who, "purchase", vendor, amount, map[string]any{"account_id": f.accounts[account]}, nil)
	}
	keeps := func(what string, got answer, want string) {
		f.t.Helper()
		row := f.read("Invoice", f.must(what, got, http.StatusCreated).data["id"])
		if said := budgetWarnings(row); want == "" && said != "<nil>" || !strings.Contains(said, want) {
			f.t.Fatalf("%s: the bill keeps %s, want %q", what, said, want)
		}
		if want != "" && ruledBy(row, key) != strings.Contains(want, "(") {
			f.t.Fatalf("%s: the bill says of the rule %v", what, row["raw_payload"])
		}
	}
	// Each part spends another account's budget.
	usual := func(when, account string) {
		f.t.Helper()
		f.budget(account)
		keeps(when+", most of the budget", bill(f.accountant, account, 900), "")
		keeps(when+", over the budget", bill(f.accountant, account, 200), "1100.00 exceeds the budget of 1000.00 by 100.00")
	}
	usual("without a rule", "6300")
	f.budget("1200")
	order := ordered(manager, 900)
	f.must("a supervisor approves the order", decide(supervisor, order), http.StatusOK)
	orderKeeps("within the budget", order, "")

	f.budget("6200")
	f.put(key, rule{
		reads: []string{"utilization_pct", "document_type"}, answers: []string{"action", "reason"},
		rows: [][]string{
			{`> 200`, ``, `"block"`, `"Never twice the budget"`},
			{`> 100`, ``, `"require_approval"`, `"Rana decides past the budget"`},
			{`>= 50`, `"purchase_invoice"`, `"warn"`, `"Half of it is gone"`},
			{``, ``, `"allow"`, `""`},
		},
	})
	const asks = "exceeds the budget of 1000.00 by 100.00 (Rana decides past the budget). Somebody who may approve budgets, such as a company administrator, has to do this"
	keeps("a small bill", bill(f.accountant, "6200", 100), "")
	keeps("half of the budget", bill(f.accountant, "6200", 500), "this document takes it to 600.00 of 1000.00 (60%) (Half of it is gone)")
	f.namesRule("past the budget", bill(f.accountant, "6200", 500), key, asks)
	f.namesRule("past the budget, entered as paid", f.paidExpense(f.accountant, "utilities", 500, nil), key, asks)
	if got := f.spent("6200"); !got.Equal(decimal.NewFromInt(600)) {
		f.t.Fatalf("a refused document is in the books: %s", got)
	}
	keeps("past the budget, by an administrator", bill(admin, "6200", 500), "(Rana decides past the budget)")
	paid := f.must("past the budget, entered as paid by the owner", f.paidExpense(f.flowCompany, "utilities", 50, nil), http.StatusOK)
	if said := budgetWarnings(paid.data); !strings.Contains(said, "1150.00 exceeds the budget") {
		f.t.Errorf("the owner is not told: %s", paid.body)
	}

	booked := func(what, claim string, spent int64) {
		f.t.Helper()
		if row, got := f.read("Expense", claim), f.spent("6200"); row["status"] != "approved" || !got.Equal(decimal.NewFromInt(spent)) || !ruledBy(row, key) {
			f.t.Fatalf("%s: %s is spent, and the claim is %v", what, got, row)
		}
	}
	// The approval rule approves a small claim by itself. The budget rule still
	// wants somebody, so it waits for the administrators.
	claim := f.claim(f.accountant, "utilities", 40)
	sent := f.must("a small claim past the budget", f.submit(f.accountant, claim), http.StatusOK)
	if row := f.read("Expense", claim); sent.data["status"] != "pending" || row["status"] != "pending" ||
		!strings.Contains(budgetWarnings(sent.data), "(Rana decides past the budget)") || !strings.Contains(budgetWarnings(row), "(Rana decides past the budget)") {
		f.t.Fatalf("the claim is stored as %v\n%s", row, sent.body)
	}
	for _, who := range []*flowCompany{f.as("accountant"), manager} {
		if got := decide(who, claim); got.status < 400 {
			f.t.Fatalf("somebody without a say over budgets approved it: %s", got.body)
		}
	}
	f.must("an administrator approves it", decide(admin, claim), http.StatusOK)
	booked("a small claim", claim, 1190)
	// One that goes to an approver anyway is held against the budget when they
	// approve it. A manager may approve expenses, but not budgets.
	chain := func(from float64, roles ...string) {
		f.t.Helper()
		var stages []any
		for _, role := range roles {
			stages = append(stages, map[string]any{"name": role, "approver": map[string]any{"type": "role", "role": role}, "required_approvals": 1})
		}
		f.must("who approves claims", f.create(f.first, "ApprovalChain", map[string]any{
			"name": fmt.Sprintf("Claims from %v", from), "record_type": "expense", "min_amount": from, "is_active": true, "stages": stages,
		}), http.StatusCreated)
	}
	chain(200, "manager")
	claim = f.claim(f.accountant, "utilities", 250)
	f.must("a large claim past the budget", f.submit(f.accountant, claim), http.StatusOK)
	f.namesRule("a manager approves it", decide(manager, claim), key, "(Rana decides past the budget)")
	f.must("an administrator approves the large one", decide(admin, claim), http.StatusOK)
	booked("a large claim", claim, 1440)
	// An administrator who approved it first, or sent it, had their say.
	chain(300, "company_admin", "manager")
	claim = f.claim(f.accountant, "utilities", 300)
	f.must("a claim for two approvers", f.submit(f.accountant, claim), http.StatusOK)
	f.must("an administrator approves it first", decide(admin, claim), http.StatusOK)
	f.must("a manager approves it last", decide(manager, claim), http.StatusOK)
	booked("a claim for two approvers", claim, 1740)
	f.namesRule("twice the budget, by the owner", bill(f.flowCompany, "6200", 900), key, "(Never twice the budget)")

	const past = " exceeds the budget of 1000.00 by %d.00 (Rana decides past the budget)"
	order = ordered(manager, 200)
	f.namesRule("a supervisor approves an order past the budget", decide(supervisor, order), key, "(Rana decides past the budget)")
	f.must("an administrator approves the order", decide(admin, order), http.StatusOK)
	orderKeeps("past the budget", order, fmt.Sprintf(past, 100))
	order = ordered(f.flowCompany, 50)
	f.must("a supervisor approves what the owner orders", decide(supervisor, order), http.StatusOK)
	orderKeeps("ordered by the owner", order, fmt.Sprintf(past, 150))

	f.turnOff(key)
	usual("after the rule", "6500")
	order = ordered(manager, 100)
	f.must("a supervisor approves the last order", decide(supervisor, order), http.StatusOK)
	orderKeeps("after the rule", order, "1250.00 exceeds the budget of 1000.00 by 250.00]")
}
