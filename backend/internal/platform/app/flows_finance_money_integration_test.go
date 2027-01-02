//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/jobs"
)

// What a company's workflows hear of its payments, refunds, deposits, expenses
// and journals, and of what its orders are billed and paid, is told once, with
// the record as it is then, and a rule of its own can refuse it: then nothing
// of it stays. What only follows from a change that was let through is told,
// and no rule stops it.
func TestFlowsFinanceMoney(t *testing.T) {
	f := moneyFlow{booksFlow: booksFlow{newFinanceFlow(t)}}
	f.session = f.drawer()
	t.Run("a payment and its reversal are booked once", func(t *testing.T) { f.in(t).paymentReplay() })
	t.Run("timestamp ties replay the same payment", func(t *testing.T) {
		f := f.in(t)
		for _, nanos := range []time.Duration{125500, 126500, 123456500, 123457500} {
			f.replayReceipt(time.Now().UTC().Truncate(time.Second).Add(nanos))
		}
	})
	t.Run("a payment that is taken back", func(t *testing.T) { f.in(t).voidedPayment() })
	t.Run("credit that is paid back", func(t *testing.T) { f.in(t).refunds() })
	t.Run("a deposit on an order", func(t *testing.T) { f.in(t).deposits() })
	t.Run("an order and its invoices", func(t *testing.T) { f.in(t).billing() })
	t.Run("what nobody may edit", func(t *testing.T) { f.in(t).settled() })
	t.Run("an expense", func(t *testing.T) { f.in(t).expenses() })
	t.Run("a journal", func(t *testing.T) { f.in(t).journals() })
	t.Run("a journal that repeats", func(t *testing.T) { f.in(t).repeats() })
	t.Run("what a rule writes on it", func(t *testing.T) { f.in(t).labels() })
	t.Run("steps of a workflow", func(t *testing.T) { f.in(t).steps() })
	t.Run("rules on what people do", func(t *testing.T) { f.in(t).actions() })
}

// moneyFlow is the shop of the books, with a till that session has opened.
type moneyFlow struct {
	booksFlow
	session string
}

func (f moneyFlow) in(t *testing.T) moneyFlow {
	f.booksFlow = f.booksFlow.in(t)
	return f
}

// tells is what it is for the books, and looks at the documents of money too.
func (f moneyFlow) tells(h happening) any {
	f.t.Helper()
	if h.rule != "" {
		before := f.documents()
		f.leaves(h.what, func() {
			f.platform().refuseWhen(h.rule, shopSaysNo, h.when)
			f.refused(h.what+", which the rule refuses", h.do(), h.rule, shopSaysNo)
			f.turnOff(h.rule)
		})
		if now := f.documents(); !maps.Equal(before, now) {
			f.t.Fatalf("%s: refused, it still changed a document: %v, was %v", h.what, now, before)
		}
		h.rule = ""
	}
	return f.booksFlow.tells(h)
}

func (f moneyFlow) documents() map[string]string {
	f.t.Helper()
	out := map[string]string{}
	for _, table := range []string{"cash_movements", "credit_refund_allocations", "deposit_uses", "expenses", "invoice_allocations", "sales_orders"} {
		out[table] = f.platform().text(`SELECT md5(COALESCE(string_agg(r::text, '|' ORDER BY r::text), '')) FROM `+table+` r WHERE r.tenant_id = $1`, f.tenantID)
	}
	return out
}

// also fails unless what happens to one record tells the workflows this of
// another, whatever a rule on that one says.
func (f moneyFlow) also(h happening, happens func()) {
	f.t.Helper()
	told, _ := f.platform().news(h.record)
	if h.rule != "" {
		f.platform().refuseWhen(h.rule, shopSaysNo, h.when)
	}
	happens()
	f.clients().hears(h, h.record, len(told))
	if h.rule != "" {
		f.turnOff(h.rule)
	}
}

// paid is money that came from a customer or went to a supplier.
func (f moneyFlow) paid(party string, id any, amount float64, fields map[string]any) any {
	f.t.Helper()
	row := map[string]any{
		"payment_type": "receipt", party: id, "amount": amount, "payment_method": "bank_transfer",
		"payment_account_id": f.accounts["1010"], "status": "completed", "paid_at": time.Now().UTC().Format(time.RFC3339),
	}
	if party == "supplier_id" {
		row["payment_type"] = "disbursement"
	}
	maps.Copy(row, fields)
	return f.made("Payment", row)
}

func (f moneyFlow) replayReceipt(paidAt time.Time) any {
	f.t.Helper()
	row := map[string]any{
		"payment_type": "receipt", "customer_id": f.client(nil), "amount": 25,
		"payment_method": "bank_transfer", "payment_account_id": f.accounts["1010"],
		"idempotency_key": uuid.NewString(), "paid_at": paidAt.Format(time.RFC3339Nano),
	}
	first := f.made("Payment", row)
	if retry := f.made("Payment", row); retry != first {
		f.t.Fatalf("replaying a receipt returned %v, want %v", retry, first)
	}
	return first
}

func (f moneyFlow) paymentReplay() {
	first := f.replayReceipt(time.Now().UTC().Truncate(time.Microsecond).Add(789 * time.Nanosecond))
	void := map[string]any{"payment_id": first, "reason": "It bounced"}
	f.must("void the payment", f.do(f.first, "voidPaymentAccounting", void), http.StatusOK)
	f.must("refuse a second void", f.do(f.first, "voidPaymentAccounting", void), http.StatusUnprocessableEntity)

	var journals, unbalanced int
	err := f.pool.QueryRow(f.t.Context(), `
		WITH posted AS (
			SELECT id FROM journals WHERE company_id = $1 AND status = 'posted'
			AND dedupe_key IN ($2, $3)
		), balances AS (
			SELECT account_id FROM transaction_ledgers WHERE journal_id IN (SELECT id FROM posted)
			GROUP BY account_id HAVING SUM(debit - credit) <> 0
		)
		SELECT (SELECT count(*) FROM posted), (SELECT count(*) FROM balances)`,
		f.companyID, "payment:"+fmt.Sprint(first), "payment_void:"+fmt.Sprint(first),
	).Scan(&journals, &unbalanced)
	if err != nil {
		f.t.Fatal(err)
	}
	if journals != 2 || unbalanced != 0 {
		f.t.Fatalf("payment and reversal left %d posted journals and %d changed balances", journals, unbalanced)
	}
}

func (f moneyFlow) voidedPayment() {
	payment := f.paid("customer_id", f.client(nil), 300, nil)
	f.tells(happening{
		what: "a payment is taken back", entity: "Payment", record: payment,
		rule: "record.payment.status", when: map[string]string{"new_status": `"voided"`, "amount": `> 200`},
		do:   f.calls("voidPaymentAccounting", map[string]any{"payment_id": payment, "reason": "The wrong customer"}),
		told: told("Payment", "voided"), holds: map[string]any{"void_reason": "The wrong customer"},
	})

	// What was paid off at the counter stands on the customer's statement again.
	customer := f.client(nil)
	f.must("an invoice", f.invoice(f.accountant, "sent", customer, piece(f.product("Paint", map[string]any{"tax_category": "exempt"}), 1, 90), nil), http.StatusCreated)
	settled := f.must("they pay it", f.do(f.first, "settleCustomerDue", map[string]any{
		"customer_id": customer, "amount": 90, "payment_method": "bank_transfer", "idempotency_key": uuid.NewString(),
	}), http.StatusOK).data["payment_id"]
	f.must("take it back", f.do(f.first, "voidPaymentAccounting", map[string]any{"payment_id": settled, "reason": "It bounced"}), http.StatusOK)
	f.clients().hears(happening{
		what: "the line of the statement", entity: "CustomerTransaction", told: told("CustomerTransaction", "created"), holds: map[string]any{"amount": 90},
	}, f.one(`customer_transactions WHERE reference_id = $1 AND transaction_type = 'void_reversal'`, settled), 0)
}

// chain sends the large records of a kind to the owner until it ends.
func (f moneyFlow) chain(kind string) (end func()) {
	f.t.Helper()
	chain := f.made("ApprovalChain", map[string]any{
		"name": "Large ones " + uuid.NewString()[:8], "record_type": kind, "min_amount": 1000, "is_active": true,
		"stages": []any{map[string]any{"name": "Owner", "approver": map[string]any{"type": "role", "role": "company_admin"}, "required_approvals": 1}},
	})
	return func() {
		f.must("end the chain", f.edit(f.first, "ApprovalChain", chain, map[string]any{"is_active": false}), http.StatusOK)
	}
}

// decided is what the owner says to the request of a record.
func (f moneyFlow) decided(record any, decision string) func() answer {
	owner := f.as("company_admin")
	return func() answer {
		return owner.do(f.first, "decideApprovalRequest", map[string]any{
			"approval_id": f.one(`approval_workflows WHERE entity_id = $1 AND status = 'pending'`, record), "decision": decision, "reason": "Not this month",
		})
	}
}

// awaits is a refund that waits for the owner, who turns the first one down.
func (f moneyFlow) awaits(what string, ask func() answer, made func(answer) any) {
	f.t.Helper()
	end := f.chain("customer_refund")
	for _, decision := range [][]string{{"rejected", "cancelled", "Payment status_changed to cancelled"}, {"approved", "completed", "payment.sent to completed"}} {
		refund := f.tells(happening{
			what: what + ", asked for", entity: "Payment", rule: "record.payment.create", when: map[string]string{"status": `"pending"`},
			do: ask, made: made, told: told("Payment", "created"),
		})
		f.tells(happening{
			what: what + ", " + decision[0], entity: "Payment", record: refund, rule: "record.payment.status", when: becoming(decision[1]),
			do: f.decided(refund, decision[0]), told: decision[2:],
		})
	}
	end()
}

// credit pays a customer back what the company owes them.
func (f moneyFlow) credit() (refund func(amount float64) func() answer) {
	f.t.Helper()
	customer := f.client(nil)
	f.paid("customer_id", customer, 5000, nil)
	return func(amount float64) func() answer {
		return func() answer {
			return f.do(f.first, "refundCredit", map[string]any{
				"side": "customer", "party_id": customer, "amount": amount, "payment_account_id": f.accounts["1010"], "idempotency_key": uuid.NewString(),
			})
		}
	}
}

func (f moneyFlow) refunds() {
	refund := f.credit()
	made := f.clients().named("payment_id")
	f.tells(happening{
		what: "credit is paid back", entity: "Payment", rule: "record.payment.create", when: map[string]string{"payment_type": `"customer_refund"`, "amount": `> 100`},
		do: refund(150), made: made, told: []string{"payment.sent"}, holds: map[string]any{"status": "completed", "direction": "out"},
	})
	f.awaits("a large refund", refund(1500), made)
}

// order is a confirmed order for a service.
func (f moneyFlow) order(total float64) any {
	f.t.Helper()
	order := f.made("SalesOrder", map[string]any{
		"customer_id": f.client(nil), "items": []any{piece(f.product("Fitting", map[string]any{"tax_category": "exempt"}), 1, total)},
	})
	f.must("confirm the order", f.edit(f.first, "SalesOrder", order, map[string]any{"status": "confirmed"}), http.StatusOK)
	return order
}

// deposit moves money that is held for an order.
func (f moneyFlow) deposit(order any, function, reason string, amount float64, way map[string]any) func() answer {
	return func() answer {
		payload := map[string]any{"amount": amount, "idempotency_key": uuid.NewString()}
		maps.Copy(payload, way)
		for name, value := range map[string]any{"sales_order_id": order, "reason": reason} {
			if value != nil && value != "" {
				payload[name] = value
			}
		}
		return f.do(f.first, function, payload)
	}
}

func (f moneyFlow) bank() map[string]any {
	return map[string]any{"payment_method": "bank_transfer", "payment_account_id": f.accounts["1010"]}
}

func (moneyFlow) within(field, id string) func(answer) any {
	return func(got answer) any { of, _ := got.data[field].(map[string]any); return of[id] }
}

func (f moneyFlow) deposits() {
	order := f.order(4000)
	till := map[string]any{"payment_method": "cash", "session_id": f.session, "register_id": f.platform().text(`SELECT register_id::text FROM cashier_sessions WHERE id = $1`, f.session)}
	f.also(happening{
		what: "an order that is paid in part", entity: "SalesOrder", record: order, told: told("SalesOrder", "updated"), holds: map[string]any{"payment_status": "partially_paid"},
	}, func() {
		f.tells(happening{
			what: "a deposit is taken", entity: "Payment", rule: "record.payment.create", when: map[string]string{"payment_type": `"customer_deposit"`, "amount": `> 1000`},
			do: f.deposit(order, "takeOrderDeposit", "", 3000, f.bank()), made: f.within("deposit", "id"), told: []string{"payment.received"}, holds: map[string]any{"status": "completed", "reference_id": order},
		})
	})
	refunded := f.within("release", "refund_id")
	f.tells(happening{
		what: "a part of it is paid back", entity: "Payment", rule: "record.payment.create", when: map[string]string{"payment_type": `"deposit_refund"`},
		do: f.deposit(order, "refundOrderDeposit", "They need less", 100, till), made: refunded, told: []string{"payment.sent"}, holds: map[string]any{"payment_method": "cash"},
	})
	f.awaits("a large part of it", f.deposit(order, "refundOrderDeposit", "They need less", 1500, f.bank()), refunded)

	// Nothing but its journal records that the company keeps money it held.
	f.tells(happening{
		what: "a part of it is kept", entity: "JournalEntry", rule: "record.journalentry.create", when: map[string]string{"total_credit": `75`},
		do: f.deposit(order, "keepOrderDeposit", "Cut to size", 75, map[string]any{"account_id": f.account("4000")}),
		made: func(answer) any {
			return f.one(`journals WHERE company_id = $1 AND description LIKE 'Deposit % kept: Cut to size'`, f.companyID)
		},
		told: told("JournalEntry", "created"),
	})
	f.tells(happening{
		what: "it is held again", entity: "JournalEntry", rule: "record.journalentry.create", when: map[string]string{"total_credit": `75`},
		do: f.calls("returnKeptDeposit", map[string]any{
			"sales_order_id": order, "use_id": f.one(`deposit_uses WHERE company_id = $1 AND kind = 'kept'`, f.companyID), "reason": "They came back",
		}),
		made: func(answer) any {
			return f.one(`journals WHERE company_id = $1 AND description LIKE 'Reversal: Deposit % (They came back)'`, f.companyID)
		},
		told: told("JournalEntry", "created"),
	})

	quote := f.made("Quotation", map[string]any{"customer_id": f.client(nil), "items": []any{piece(f.product("Curtains", map[string]any{"tax_category": "exempt"}), 1, 900)}})
	for _, status := range []string{"sent", "accepted"} {
		f.must("they accept it", f.edit(f.first, "Quotation", quote, map[string]any{"status": status}), http.StatusOK)
	}
	paid := f.within("deposit", "id")(f.must("a deposit on a quotation", f.deposit(nil, "takeOrderDeposit", "", 300, map[string]any{
		"quotation_id": quote, "payment_method": "bank_transfer", "payment_account_id": f.accounts["1010"],
	})(), http.StatusOK))
	f.also(happening{
		what: "the deposit goes with it", entity: "Payment", record: paid, told: told("Payment", "updated"), holds: map[string]any{"reference_type": "sales_order"},
	}, func() {
		f.must("they order it", f.do(f.first, "convertQuotation", map[string]any{"quotation_id": quote}), http.StatusOK)
	})
}

func (f moneyFlow) account(code string) string {
	f.t.Helper()
	return f.one(`chart_of_accounts WHERE company_id = $1 AND account_code = $2`, f.companyID, code)
}

func (f moneyFlow) billing() {
	order := f.order(500)
	f.tells(happening{
		what: "an order is invoiced", entity: "SalesOrder", record: order, rule: "record.salesorder.status", when: becoming("invoiced"),
		do: f.calls("invoiceSalesOrder", map[string]any{"sales_order_id": order}), told: told("SalesOrder", "invoiced"),
	})
	invoice := fmt.Sprint(f.read("SalesOrder", order)["converted_invoice_id"])
	changes := func(what, status string) happening {
		return happening{what: what, entity: "SalesOrder", record: order, told: told("SalesOrder", "updated"), holds: map[string]any{"payment_status": status}}
	}
	var payment any
	f.also(changes("its invoice is paid", "paid"), func() {
		payment = f.paid("customer_id", f.read("Invoice", invoice)["customer_id"], 500, map[string]any{"reference_type": "invoice", "reference_id": invoice})
	})
	f.also(changes("the payment is taken back", "unpaid"), func() {
		f.must("take it back", f.do(f.first, "voidPaymentAccounting", map[string]any{"payment_id": payment, "reason": "It bounced"}), http.StatusOK)
	})
	// Whoever may cancel the invoice opens its order again with it.
	f.also(happening{
		what: "its invoice is cancelled", entity: "SalesOrder", record: order, rule: "record.salesorder.status", when: becoming("confirmed"), told: told("SalesOrder", "confirmed"),
	}, func() {
		f.must("cancel the invoice", f.edit(f.first, "Invoice", invoice, map[string]any{"status": "cancelled"}), http.StatusOK)
	})
}

// settled: a bill or a payment that is approved, and an invoice that is paid,
// was not edited by anybody, so no rule on edits is asked.
func (f moneyFlow) settled() {
	defer f.chain("supplier_bill")()
	defer f.chain("supplier_payment")()
	moves := func(what, entity string, record any, status string, does func()) {
		f.t.Helper()
		f.also(happening{what: what, entity: entity, record: record, rule: "record." + strings.ToLower(entity) + ".update", told: told(entity, status)}, does)
	}
	// Approved on the request itself, which is an edit of the request.
	owner := f.as("company_admin")
	approve := func(record any) func() {
		request := f.one(`approval_workflows WHERE entity_id = $1 AND status = 'pending'`, record)
		return func() {
			f.must("approve it", owner.edit(f.first, "ApprovalWorkflow", request, map[string]any{"status": "approved"}), http.StatusOK)
		}
	}
	supplier := f.supplier()
	bill := f.must("a large bill", f.purchase(f.accountant, "purchase", supplier, 2000, nil, map[string]any{"status": "draft"}), http.StatusCreated).data["id"]
	f.must("ask for its approval", f.issue(f.accountant, bill), http.StatusOK)
	moves("a bill is approved", "Invoice", bill, "sent", approve(bill))
	payment := f.paid("supplier_id", supplier, 2000, map[string]any{"paid_at": nil})
	moves("the bill is paid", "Invoice", bill, "paid", func() {
		moves("its payment is approved", "Payment", payment, "completed", approve(payment))
	})
	customer := f.client(nil)
	invoice := f.must("an invoice", f.invoice(f.accountant, "sent", customer, piece(f.product("Repairs", map[string]any{"tax_category": "exempt"}), 1, 80), nil), http.StatusCreated).data["id"]
	moves("a customer pays an invoice", "Invoice", invoice, "paid", func() {
		f.paid("customer_id", customer, 80, map[string]any{"reference_type": "invoice", "reference_id": invoice})
	})
}

func (f moneyFlow) expenses() {
	moves := func(what string, claim any, do func() answer, event, status string) {
		f.t.Helper()
		f.tells(happening{
			what: what, entity: "Expense", record: claim, do: do, rule: "record.expense.status", when: map[string]string{"new_status": fmt.Sprintf("%q", status), "amount": `> 100`},
			told: []string{event + " to " + status},
		})
	}
	submitted := func() any {
		f.t.Helper()
		claim := f.claim(f.accountant, "transport", 140)
		moves("a claim is handed in", claim, func() answer { return f.submit(f.accountant, claim) }, "expense.submitted", "pending")
		return claim
	}
	claim := submitted()
	moves("it is turned down", claim, f.decided(claim, "rejected"), "expense.rejected", "rejected")
	claim = submitted()
	moves("it is approved", claim, f.decided(claim, "approved"), "expense.approved", "approved")
	moves("it is paid out", claim, f.calls("reimburseExpense", map[string]any{"expense_id": claim}), "Expense status_changed", "paid")

	claim = submitted()
	f.must("approve it", f.decided(claim, "approved")(), http.StatusOK)
	// Its journal goes with it, whatever a rule on journals says.
	f.also(happening{
		what: "the journal of an expense that is cancelled", entity: "JournalEntry", record: f.one(`journals WHERE company_id = $1 AND reference_id = $2`, f.companyID, claim),
		rule: "record.journalentry.status", when: becoming("reversed"), told: told("JournalEntry", "reversed"),
	}, func() {
		moves("an approved one is cancelled", claim, f.calls("cancelExpense", map[string]any{"expense_id": claim, "reason": "Entered twice"}), "Expense status_changed", "cancelled")
	})

	for what, do := range map[string]func() answer{
		"an expense that was paid": func() answer { return f.paidExpense(f.accountant, "supplies", 120, nil) },
		"one paid from the drawer": func() answer {
			return f.do(f.first, "recordPettyCashExpense", map[string]any{
				"session_id": f.session, "amount": 120, "category": "supplies", "description": "Bought", "idempotency_key": uuid.NewString(),
			})
		},
	} {
		f.tells(happening{
			what: what, entity: "Expense", rule: "record.expense.create", when: map[string]string{"category": `"supplies"`, "amount": `> 100`},
			do: do, made: f.within("expense", "id"), told: []string{"expense.recorded"},
		})
	}
}

// draftJournal is a journal somebody wrote by hand.
func (f moneyFlow) draftJournal(what string, amount float64, day time.Time) any {
	f.t.Helper()
	return f.made("JournalEntry", map[string]any{
		"journal_date": day.Format(time.DateOnly), "description": what, "status": "draft",
		"entries": []any{
			map[string]any{"account_id": f.accounts["6100"], "debit": amount, "credit": 0},
			map[string]any{"account_id": f.accounts["2100"], "debit": 0, "credit": amount},
		},
	})
}

func (f moneyFlow) journals() {
	today := time.Now().UTC()
	moves := func(what string, journal any, do func() answer, event, status string) {
		f.t.Helper()
		f.tells(happening{
			what: what, entity: "JournalEntry", record: journal, do: do, rule: "record.journalentry.status", when: becoming(status), told: []string{event + " to " + status},
		})
	}
	post := func(journal any) func() answer { return f.calls("postJournal", map[string]any{"journal_id": journal}) }
	journal := f.draftJournal("Rent", 90, today)
	moves("a journal is posted", journal, post(journal), "journal.posted", "posted")
	moves("it is reversed", journal, f.calls("reverseJournal", map[string]any{"journal_id": journal, "reason": "Twice"}), "journal.reversed", "reversed")

	end := f.chain("journal_entry")
	journal = f.draftJournal("Rent of the year", 9000, today)
	moves("a large one waits", journal, post(journal), "JournalEntry status_changed", "pending")
	moves("the owner sends it back", journal, f.decided(journal, "rejected"), "JournalEntry status_changed", "draft")
	f.must("post it again", post(journal)(), http.StatusOK)
	moves("the owner lets it through", journal, f.decided(journal, "approved"), "journal.posted", "posted")
	end()

	// The journal of a payment follows from it, whatever a rule on journals says.
	const written = "record.journalentry.create"
	f.platform().refuseWhen(written, shopSaysNo, map[string]string{"total_debit": `60`})
	payment := f.paid("customer_id", f.client(nil), 60, nil)
	f.turnOff(written)
	f.clients().hears(happening{
		what: "the journal of a payment", entity: "JournalEntry", told: told("JournalEntry", "created"), holds: map[string]any{"status": "posted", "is_auto_generated": true},
	}, f.one(`journals WHERE company_id = $1 AND reference_id = $2`, f.companyID, payment), 0)

	// Nothing but its journal records what foreign money is worth at the end of a month.
	day := func(back int) string { return today.AddDate(0, 0, -back).Format(time.DateOnly) }
	for back, rate := range map[int]float64{3: 1.1, 1: 1.2} {
		f.made("ExchangeRate", map[string]any{"from_currency": "EUR", "to_currency": "USD", "rate": rate, "effective_date": day(back)})
	}
	f.must("an invoice in euros", f.invoice(f.accountant, "sent", f.client(nil), piece(f.product("Export", map[string]any{"tax_category": "exempt"}), 1, 1000),
		map[string]any{"currency": "EUR", "invoice_date": day(2)}), http.StatusCreated)
	f.tells(happening{
		what: "foreign money is valued", entity: "JournalEntry", rule: written, when: map[string]string{"journal_type": `"fx_revaluation"`},
		do: f.calls("revalueForeignCurrency", map[string]any{"as_of": day(1)}), made: f.clients().named("journal_id"),
		told: told("JournalEntry", "created"), holds: map[string]any{"total_debit": 100},
	})
}

func (f moneyFlow) repeats() {
	const job, copies = "recurring-journals", `journals WHERE recurring_source_id = $1`
	yesterday := time.Now().UTC().AddDate(0, 0, -1)
	day := yesterday.Format(time.DateOnly)
	draft := func(what string) any { return f.draftJournal(what, 90, yesterday.AddDate(0, 0, -20)) }
	scheduled := func(what string, journal any, function string, payload, holds map[string]any) {
		f.t.Helper()
		payload["journal_id"] = journal
		f.tells(happening{what: what, entity: "JournalEntry", record: journal, do: f.calls(function, payload), told: told("JournalEntry", "updated"), holds: holds})
	}
	monthly := func(journal any, posts bool) any {
		f.t.Helper()
		scheduled("a journal repeats", journal, "setJournalRecurrence", map[string]any{"frequency": "monthly", "next_date": day, "auto_post": posts}, map[string]any{"is_recurring": true})
		return journal
	}
	journal := monthly(draft("Rent of a stand"), false)
	scheduled("it stops", journal, "stopJournalRecurrence", map[string]any{}, map[string]any{"is_recurring": false})

	posted := func(what string) any {
		f.t.Helper()
		journal := draft(what)
		f.must("post it", f.do(f.first, "postJournal", map[string]any{"journal_id": journal}), http.StatusOK)
		return journal
	}
	reversing := func(what string) any {
		f.t.Helper()
		journal := posted(what)
		scheduled("a journal reverses itself", journal, "setJournalReversalDate", map[string]any{"reverse_on": day}, nil)
		return journal
	}
	shop, garage, hall := monthly(draft("Rent of the shop"), false), monthly(posted("Rent of the garage"), true), reversing("Rent of the hall")
	store, yard, barn := monthly(draft("Rent of the store room"), false), monthly(posted("Rent of the yard"), true), reversing("Rent of the barn")
	const made, moved = "record.journalentry.create", "record.journalentry.status"
	f.platform().refuseWhen(made, shopSaysNo, map[string]string{"description": `"Rent of the shop"`})
	f.platform().refuseWhen(moved, shopSaysNo, map[string]string{"description": `"Rent of the garage", "Rent of the hall"`})
	f.platform().runModuleJobs(job, "finance")
	// The server the job runs on hears of a change of a rule a moment later.
	night := func(what string, over func() bool) {
		f.t.Helper()
		f.soon(what, func() bool {
			if over() {
				return true
			}
			jobs.RunNow(job)
			return false
		})
	}
	reversed := func(journal any) bool { return f.read("JournalEntry", journal)["status"] == "reversed" }
	night("the night does what no rule refuses", func() bool {
		return f.count(copies, store) == 1 && f.count(copies+` AND status = 'posted'`, yard) == 1 && reversed(barn)
	})
	for _, refused := range []struct {
		what, status string
		journal      any
		told         []string
	}{
		{"a journal that was not repeated", "draft", shop, append(told("JournalEntry", "updated", "updated"), "journal.created")},
		{"a copy that was not posted", "draft", f.one(copies, garage), []string{"journal.created", "JournalEntry updated"}},
		{"a journal that was not reversed", "posted", hall, append(told("JournalEntry", "updated", "updated"), "journal.created", "journal.posted to posted")},
	} {
		f.soon(refused.what+" says why", func() bool {
			return strings.Contains(fmt.Sprint(f.read("JournalEntry", refused.journal)["schedule_problem"]), shopSaysNo)
		})
		if last := f.platform().heard(refused.what, refused.journal, refused.told...); last["status"] != refused.status {
			f.t.Errorf("%s is %v", refused.what, last["status"])
		}
	}
	if n := f.count(copies, shop); n != 0 {
		f.t.Fatalf("a rule refused the copy, and %d were written", n)
	}
	f.turnOff(made)
	f.turnOff(moved)
	night("the next night does the rest", func() bool { return f.count(copies, shop) == 1 && reversed(hall) })
	for _, from := range []any{shop, store} {
		f.clients().hears(happening{
			what: "the copy of a journal", entity: "JournalEntry", told: []string{"journal.created"}, holds: map[string]any{"status": "draft", "recurring_source_id": from},
		}, f.one(copies, from), 0)
	}
	f.platform().heard("a copy that posts itself", f.one(copies, yard), "journal.created", "journal.posted to posted")
}

// labels: what a rule fills in on money that is booked, or waits, is written on
// it when the books do not depend on it.
func (f moneyFlow) labels() {
	for _, entity := range []string{"Payment", "JournalEntry", "Expense"} {
		f.must("a field of their own", f.do(f.first, "saveCustomField", map[string]any{"entity": entity, "label": "Desk", "type": "text"}), http.StatusOK)
	}
	defer f.chain("customer_refund")()
	defer f.chain("journal_entry")()
	order, refund, journal := f.order(4000), f.credit(), f.draftJournal("Rent of the year", 9000, time.Now().UTC())
	claim, refunded := f.claim(f.accountant, "transport", 140), f.within("release", "refund_id")
	const newPayment = "record.payment.create"
	for _, h := range []happening{
		{what: "a deposit", entity: "Payment", rule: newPayment, do: f.deposit(order, "takeOrderDeposit", "", 3000, f.bank()), made: f.within("deposit", "id"), told: []string{"payment.received"}},
		{what: "a deposit that is paid back", entity: "Payment", rule: newPayment, do: f.deposit(order, "refundOrderDeposit", "Less", 100, f.bank()), made: refunded, told: []string{"payment.sent"}},
		{what: "one that waits", entity: "Payment", rule: newPayment, do: f.deposit(order, "refundOrderDeposit", "Less", 1500, f.bank()), made: refunded, told: told("Payment", "created")},
		{what: "a deposit that is kept", entity: "JournalEntry", rule: "record.journalentry.create", do: f.deposit(order, "keepOrderDeposit", "Cut", 75, map[string]any{"account_id": f.account("4000")}), made: func(answer) any {
			return f.one(`journals WHERE company_id = $1 AND description LIKE 'Deposit % kept: Cut'`, f.companyID)
		}, told: told("JournalEntry", "created")},
		{what: "credit that is paid back", entity: "Payment", rule: newPayment, do: refund(150), made: f.clients().named("payment_id"), told: []string{"payment.sent"}},
		{what: "a refund that waits", entity: "Payment", rule: newPayment, do: refund(1500), made: f.clients().named("payment_id"), told: told("Payment", "created")},
		{what: "a journal that waits", entity: "JournalEntry", record: journal, rule: "record.journalentry.status", do: f.calls("postJournal", map[string]any{"journal_id": journal}), told: told("JournalEntry", "pending")},
		{what: "a claim that waits", entity: "Expense", record: claim, rule: "record.expense.status", do: func() answer { return f.submit(f.accountant, claim) }, told: []string{"expense.submitted to pending"}},
		{what: "an expense that was paid", entity: "Expense", rule: "record.expense.create", do: func() answer { return f.paidExpense(f.accountant, "supplies", 120, nil) }, made: f.within("expense", "id"), told: []string{"expense.recorded"}},
	} {
		earlier := 0
		if h.record != nil {
			said, _ := f.platform().news(h.record)
			earlier = len(said)
		}
		f.put(h.rule, rule{answers: []string{"set.custom_fields.desk"}, rows: [][]string{{`"Front"`}}})
		got := f.must(h.what, h.do(), http.StatusOK)
		f.turnOff(h.rule)
		if h.made != nil {
			h.record = h.made(got)
		}
		said, payloads := f.platform().news(h.record)
		desk := map[string]any{"desk": "Front"}
		if last, stored := payloads[len(payloads)-1], f.read(h.entity, h.record); !slices.Equal(said[earlier:], h.told) ||
			!f.clients().equal(last["custom_fields"], desk) || !f.clients().equal(stored["custom_fields"], desk) {
			f.t.Errorf("%s: the workflows were told %q with %v, and the record has %v", h.what, said[earlier:], last["custom_fields"], stored["custom_fields"])
		}
	}
}

func (f moneyFlow) steps() {
	supplier := f.supplier()
	bill := f.must("a bill", f.purchase(f.accountant, "purchase", supplier, 80, nil, nil), http.StatusCreated).data["id"]
	stop := f.onEvent("payment.sent", "Payment", "apply_to_open_invoices")
	f.paid("supplier_id", supplier, 80, nil)
	f.soon("the workflow pays the bill with it", func() bool { return f.read("Invoice", bill)["status"] == "paid" })
	stop()

	stop = f.onEvent("expense.submitted", "Expense", "cancel")
	claim := f.claim(f.accountant, "transport", 140)
	f.must("hand it in", f.submit(f.accountant, claim), http.StatusOK)
	f.soon("the workflow takes the claim back", func() bool { return f.read("Expense", claim)["status"] == "cancelled" })
	stop()
}

// actions: a rule on what people do reads the record they do it to, and what
// they ask for.
func (f moneyFlow) actions() {
	yesterday := time.Now().UTC().AddDate(0, 0, -1)
	journal, claim := f.draftJournal("Rent of a stand", 90, yesterday), f.claim(f.accountant, "transport", 140)
	supplier := f.supplier()
	payment := f.paid("supplier_id", supplier, 60, nil)
	bill := f.must("a bill", f.purchase(f.accountant, "purchase", supplier, 80, nil, nil), http.StatusCreated).data["id"]
	for _, action := range []struct {
		function, field, cell string
		payload               map[string]any
	}{
		{"setJournalRecurrence", "description", `"Rent of a stand"`, map[string]any{"journal_id": journal, "frequency": "monthly", "next_date": yesterday.AddDate(0, 1, 0).Format(time.DateOnly)}},
		{"stopJournalRecurrence", "recurring_frequency", `"monthly"`, map[string]any{"journal_id": journal}},
		{"setJournalReversalDate", "status", `"draft"`, map[string]any{"journal_id": journal, "reverse_on": yesterday.AddDate(0, 1, 0).Format(time.DateOnly)}},
		{"cancelExpense", "amount", `> 100`, map[string]any{"expense_id": claim, "reason": "Twice"}},
		{"applyPaymentToOpenInvoices", "amount", `60`, map[string]any{"payment_id": payment}},
		{"voidPaymentAccounting", "request.reason", `"Twice"`, map[string]any{"payment_id": payment, "reason": "Twice"}},
		{"createSupplierCreditNote", "balance_due", `80`, map[string]any{
			"bill_id": bill, "reason": "Torn", "date": time.Now().UTC().Format(time.DateOnly), "idempotency_key": uuid.NewString(), "lines": []any{map[string]any{"line": 0, "amount": 80}},
		}},
	} {
		f.forbids(action.function, action.field, action.cell, action.payload)
		f.must(action.function+" without the rule", f.do(f.first, action.function, action.payload), http.StatusOK)
	}
}
